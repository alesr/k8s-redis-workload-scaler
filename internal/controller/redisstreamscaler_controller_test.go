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

	"github.com/alicebob/miniredis/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/redis/go-redis/v9"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	autoscalingv1alpha1 "github.com/alesr/k8s-redis-workload-scaler/api/v1alpha1"
)

var _ = Describe("RedisStreamScaler Controller", func() {
	Context("When reconciling a resource", func() {
		const (
			resourceName   = "test-resource"
			deploymentName = "worker-deployment"
			streamName     = "events"
			groupName      = "workers"
		)

		var (
			ctx                context.Context
			mr                 *miniredis.Miniredis
			typeNamespacedName types.NamespacedName
		)

		BeforeEach(func() {
			ctx = context.Background()

			typeNamespacedName = types.NamespacedName{
				Name:      resourceName,
				Namespace: "default",
			}

			var err error
			mr, err = miniredis.Run()
			Expect(err).NotTo(HaveOccurred())

			rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
			defer func() {
				Expect(rdb.Close()).To(Succeed())
			}()

			Expect(rdb.XGroupCreateMkStream(ctx, streamName, groupName, "0").Err()).NotTo(HaveOccurred())

			replicas := int32(1)

			deploy := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      deploymentName,
					Namespace: "default",
				},
				Spec: appsv1.DeploymentSpec{
					Replicas: &replicas,
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{"app": deploymentName},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{"app": deploymentName},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{
								Name:  "worker",
								Image: "example.com/worker:latest",
							}},
						},
					},
				},
			}

			err = k8sClient.Get(ctx, types.NamespacedName{Name: deploymentName, Namespace: "default"}, deploy)
			if err != nil && errors.IsNotFound(err) {
				Expect(k8sClient.Create(ctx, deploy)).To(Succeed())
			}

			scaler := &autoscalingv1alpha1.RedisStreamScaler{}

			err = k8sClient.Get(ctx, typeNamespacedName, scaler)
			if errors.IsNotFound(err) {
				resource := &autoscalingv1alpha1.RedisStreamScaler{
					ObjectMeta: metav1.ObjectMeta{
						Name:      resourceName,
						Namespace: "default",
					},
					Spec: autoscalingv1alpha1.RedisStreamScalerSpec{
						ScaleTargetRef: deploymentName,
						RedisAddr:      mr.Addr(),
						StreamName:     streamName,
						GroupName:      groupName,
						MinReplicas:    1,
						MaxReplicas:    5,
						TasksPerPod:    10,
					},
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			} else {
				Expect(err).NotTo(HaveOccurred())
			}
		})

		AfterEach(func() {
			resource := &autoscalingv1alpha1.RedisStreamScaler{}

			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			if err == nil {
				Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
			}

			deploy := &appsv1.Deployment{}

			err = k8sClient.Get(ctx, types.NamespacedName{Name: deploymentName, Namespace: "default"}, deploy)
			if err == nil {
				Expect(k8sClient.Delete(ctx, deploy)).To(Succeed())
			}

			if mr != nil {
				mr.Close()
			}
		})

		It("should successfully reconcile the resource", func() {
			controllerReconciler := &RedisStreamScalerReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}

			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})

			Expect(err).NotTo(HaveOccurred())

			var updated autoscalingv1alpha1.RedisStreamScaler

			Expect(k8sClient.Get(ctx, typeNamespacedName, &updated)).To(Succeed())
			Expect(updated.Status.CurrentReplicas).To(Equal(int32(1)))
		})
	})
})
