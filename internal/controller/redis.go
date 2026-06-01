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
	"sync"

	"github.com/redis/go-redis/v9"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	autoscalingv1alpha1 "github.com/alesr/k8s-redis-workload-scaler/api/v1alpha1"
)

type redisConnConfig struct {
	addr     string
	password string
}

func (c redisConnConfig) cacheKey() string {
	return c.addr + "\x00" + c.password
}

// resolveRedisConfig loads address and optional password from spec and Secrets.
func resolveRedisConfig(ctx context.Context, c client.Client, namespace string, spec autoscalingv1alpha1.RedisStreamScalerSpec) (redisConnConfig, error) {
	var cfg redisConnConfig

	if spec.RedisAddressSecret != nil {
		addr, err := readSecretKey(ctx, c, namespace, spec.RedisAddressSecret)
		if err != nil {
			return cfg, fmt.Errorf("redis address secret: %w", err)
		}
		cfg.addr = addr
	} else {
		cfg.addr = spec.RedisAddr
	}

	if cfg.addr == "" {
		return cfg, fmt.Errorf("redis address is empty: set spec.redisAddr or spec.redisAddressSecret")
	}

	if spec.RedisPasswordSecret != nil {
		password, err := readSecretKey(ctx, c, namespace, spec.RedisPasswordSecret)
		if err != nil {
			return cfg, fmt.Errorf("redis password secret: %w", err)
		}

		cfg.password = password
	}
	return cfg, nil
}

func readSecretKey(ctx context.Context, c client.Client, namespace string, ref *corev1.SecretKeySelector) (string, error) {
	if ref == nil {
		return "", fmt.Errorf("secret key selector is nil")
	}

	var secret corev1.Secret
	if err := c.Get(ctx, types.NamespacedName{Namespace: namespace, Name: ref.Name}, &secret); err != nil {
		return "", err
	}

	value, ok := secret.Data[ref.Key]
	if !ok {
		return "", fmt.Errorf("secret %s/%s has no key %q", namespace, ref.Name, ref.Key)
	}
	return string(value), nil
}

type redisClientPool struct {
	mu      sync.Mutex
	clients map[string]*redis.Client
}

func newRedisClientPool() *redisClientPool {
	return &redisClientPool{clients: make(map[string]*redis.Client)}
}

func (p *redisClientPool) get(cfg redisConnConfig) *redis.Client {
	key := cfg.cacheKey()

	p.mu.Lock()
	defer p.mu.Unlock()

	if client, ok := p.clients[key]; ok {
		return client
	}

	opts := &redis.Options{Addr: cfg.addr}
	if cfg.password != "" {
		opts.Password = cfg.password
	}
	client := redis.NewClient(opts)
	p.clients[key] = client
	return client
}
