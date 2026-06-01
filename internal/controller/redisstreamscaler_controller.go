/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	engine "github.com/alesr/autoscaler-engine"
	adapters "github.com/alesr/autoscaler-engine/adapters"
	autoscalingv1alpha1 "github.com/alesr/k8s-redis-workload-scaler/api/v1alpha1"
)

const (
	defaultCooldownPeriod = 30 * time.Second
	defaultPollInterval   = 10 * time.Second
	errorRequeueInterval  = 5 * time.Second
)

type k8sBacklogProvider struct {
	redisClient *redis.Client
	streamName  string
	groupName   string
	lastBacklog int64
}

func (p *k8sBacklogProvider) GetBacklog(ctx context.Context) (int64, error) {
	adapter := adapters.NewRedisBacklog(p.redisClient, p.streamName, p.groupName)

	backlog, err := adapter.GetBacklog(ctx)
	if err != nil {
		return 0, err
	}

	p.lastBacklog = backlog
	return backlog, nil
}

type k8sWorkloadScaler struct {
	client    client.Client
	namespace string
	targetRef string

	currentReplicas int32
	desiredReplicas int32
}

func (s *k8sWorkloadScaler) GetReplicas(ctx context.Context) (int32, error) {
	var deploy appsv1.Deployment

	if err := s.client.Get(ctx, client.ObjectKey{Namespace: s.namespace, Name: s.targetRef}, &deploy); err != nil {
		return 0, err
	}

	replicas := int32(1)

	if deploy.Spec.Replicas != nil {
		replicas = *deploy.Spec.Replicas
	}

	s.currentReplicas = replicas
	s.desiredReplicas = replicas
	return replicas, nil
}

func (s *k8sWorkloadScaler) SetReplicas(ctx context.Context, replicas int32) error {
	var deploy appsv1.Deployment

	if err := s.client.Get(ctx, client.ObjectKey{Namespace: s.namespace, Name: s.targetRef}, &deploy); err != nil {
		return err
	}

	deploy.Spec.Replicas = &replicas

	if err := s.client.Update(ctx, &deploy); err != nil {
		return err
	}

	s.desiredReplicas = replicas
	return nil
}

// RedisStreamScalerReconciler reconciles a RedisStreamScaler object.
type RedisStreamScalerReconciler struct {
	client.Client
	Scheme       *runtime.Scheme
	Recorder     record.EventRecorder
	redisClients *redisClientPool
}

// +kubebuilder:rbac:groups=autoscaling.alesr.me,resources=redisstreamscalers,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=autoscaling.alesr.me,resources=redisstreamscalers/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=autoscaling.alesr.me,resources=redisstreamscalers/finalizers,verbs=update
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch
// +kubebuilder:rbac:groups=events.k8s.io,resources=events,verbs=create;patch

func (r *RedisStreamScalerReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	if r.redisClients == nil {
		r.redisClients = newRedisClientPool()
	}

	var instance autoscalingv1alpha1.RedisStreamScaler

	if err := r.Get(ctx, req.NamespacedName, &instance); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	replicasBefore, err := r.currentTargetReplicas(ctx, &instance)
	if err != nil {
		return r.failReconcile(ctx, &instance, err)
	}

	var lastScaleUpTime time.Time
	if instance.Status.LastScaleUpTime != nil {
		lastScaleUpTime = instance.Status.LastScaleUpTime.Time
	}

	redisCfg, err := resolveRedisConfig(ctx, r.Client, instance.Namespace, instance.Spec)
	if err != nil {
		return r.failReconcile(ctx, &instance, err)
	}

	prov := &k8sBacklogProvider{
		redisClient: r.redisClients.get(redisCfg),
		streamName:  instance.Spec.StreamName,
		groupName:   instance.Spec.GroupName,
	}

	scal := &k8sWorkloadScaler{
		client:    r.Client,
		namespace: instance.Namespace,
		targetRef: instance.Spec.ScaleTargetRef,
	}

	cfg := engine.Config{
		TasksPerWorker: int64(instance.Spec.TasksPerPod),
		MaxWorkers:     instance.Spec.MaxReplicas,
		MinWorkers:     instance.Spec.MinReplicas,
		CooldownPeriod: cooldownPeriod(instance.Spec),
	}

	eng := engine.New(slog.Default(), prov, scal, cfg)

	newScaleUpTime, err := eng.Reconcile(ctx, lastScaleUpTime)
	if err != nil {
		return r.failReconcile(ctx, &instance, err)
	}

	status := instance.Status
	status.CurrentBacklog = prov.lastBacklog
	status.CurrentReplicas = scal.desiredReplicas

	if !newScaleUpTime.IsZero() {
		t := metav1.NewTime(newScaleUpTime)
		status.LastScaleUpTime = &t
	}

	meta.SetStatusCondition(&status.Conditions, metav1.Condition{
		Type:    "Available",
		Status:  metav1.ConditionTrue,
		Reason:  "ScalingActive",
		Message: "Metrics processed and target Deployment synchronized",
	})

	meta.SetStatusCondition(&status.Conditions, metav1.Condition{
		Type:    "Degraded",
		Status:  metav1.ConditionFalse,
		Reason:  "ScalingActive",
		Message: "Scaling loop completed successfully",
	})

	if err := r.patchStatus(ctx, req.NamespacedName, status); err != nil {
		return ctrl.Result{}, err
	}

	if r.Recorder != nil && scal.desiredReplicas != replicasBefore {
		r.Recorder.Eventf(&instance, corev1.EventTypeNormal, "Scaled",
			"Scaled Deployment %s from %d to %d replicas (backlog %d)",
			instance.Spec.ScaleTargetRef, replicasBefore, scal.desiredReplicas, prov.lastBacklog)
	}
	return ctrl.Result{RequeueAfter: pollInterval(instance.Spec)}, nil
}

func (r *RedisStreamScalerReconciler) failReconcile(
	ctx context.Context,
	instance *autoscalingv1alpha1.RedisStreamScaler,
	err error,
) (ctrl.Result, error) {
	log.FromContext(ctx).Error(err, "Scaling evaluation loop encountered an execution error")

	status := instance.Status

	meta.SetStatusCondition(&status.Conditions, metav1.Condition{
		Type:    "Degraded",
		Status:  metav1.ConditionTrue,
		Reason:  "EngineExecutionFailed",
		Message: err.Error(),
	})

	meta.SetStatusCondition(&status.Conditions, metav1.Condition{
		Type:    "Available",
		Status:  metav1.ConditionFalse,
		Reason:  "EngineExecutionFailed",
		Message: err.Error(),
	})

	if patchErr := r.patchStatus(ctx, types.NamespacedName{Name: instance.Name, Namespace: instance.Namespace}, status); patchErr != nil {
		return ctrl.Result{}, patchErr
	}

	if r.Recorder != nil {
		r.Recorder.Eventf(instance, corev1.EventTypeWarning, "ReconcileFailed", "%v", err)
	}
	return ctrl.Result{RequeueAfter: errorRequeueInterval}, nil
}

func (r *RedisStreamScalerReconciler) patchStatus(
	ctx context.Context,
	nn types.NamespacedName,
	status autoscalingv1alpha1.RedisStreamScalerStatus,
) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest autoscalingv1alpha1.RedisStreamScaler

		if err := r.Get(ctx, nn, &latest); err != nil {
			return err
		}

		latest.Status = status
		return r.Status().Update(ctx, &latest)
	})
}

func (r *RedisStreamScalerReconciler) currentTargetReplicas(
	ctx context.Context,
	instance *autoscalingv1alpha1.RedisStreamScaler,
) (int32, error) {
	var deploy appsv1.Deployment

	if err := r.Get(ctx, client.ObjectKey{
		Namespace: instance.Namespace,
		Name:      instance.Spec.ScaleTargetRef,
	}, &deploy); err != nil {
		if errors.IsNotFound(err) {
			return 0, fmt.Errorf("target Deployment %q not found", instance.Spec.ScaleTargetRef)
		}
		return 0, err
	}

	if deploy.Spec.Replicas == nil {
		return 1, nil
	}
	return *deploy.Spec.Replicas, nil
}

func cooldownPeriod(spec autoscalingv1alpha1.RedisStreamScalerSpec) time.Duration {
	if spec.CooldownPeriod != nil && spec.CooldownPeriod.Duration > 0 {
		return spec.CooldownPeriod.Duration
	}
	return defaultCooldownPeriod
}

func pollInterval(spec autoscalingv1alpha1.RedisStreamScalerSpec) time.Duration {
	if spec.PollInterval != nil && spec.PollInterval.Duration > 0 {
		return spec.PollInterval.Duration
	}
	return defaultPollInterval
}

func (r *RedisStreamScalerReconciler) deploymentToRedisStreamScalers(
	ctx context.Context,
	obj client.Object,
) []reconcile.Request {
	deploy, ok := obj.(*appsv1.Deployment)
	if !ok {
		return nil
	}

	var list autoscalingv1alpha1.RedisStreamScalerList

	if err := r.List(ctx, &list, client.InNamespace(deploy.Namespace)); err != nil {
		return nil
	}

	var requests []reconcile.Request

	for i := range list.Items {
		if list.Items[i].Spec.ScaleTargetRef == deploy.Name {
			requests = append(requests, reconcile.Request{
				NamespacedName: types.NamespacedName{
					Name:      list.Items[i].Name,
					Namespace: list.Items[i].Namespace,
				},
			})
		}
	}
	return requests
}

func (r *RedisStreamScalerReconciler) SetupWithManager(mgr ctrl.Manager) error {
	if r.redisClients == nil {
		r.redisClients = newRedisClientPool()
	}

	return ctrl.NewControllerManagedBy(mgr).
		For(&autoscalingv1alpha1.RedisStreamScaler{}).
		Watches(
			&appsv1.Deployment{},
			handler.EnqueueRequestsFromMapFunc(r.deploymentToRedisStreamScalers),
		).
		Named("redisstreamscaler").
		Complete(r)
}
