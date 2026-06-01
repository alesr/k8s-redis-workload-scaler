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
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	autoscalingv1alpha1 "github.com/alesr/k8s-redis-workload-scaler/api/v1alpha1"
)

func TestCooldownPeriod(t *testing.T) {
	t.Parallel()

	spec := autoscalingv1alpha1.RedisStreamScalerSpec{}
	if got := cooldownPeriod(spec); got != defaultCooldownPeriod {
		t.Fatalf("expected default %v, got %v", defaultCooldownPeriod, got)
	}

	d := metav1.Duration{Duration: defaultCooldownPeriod * 2}
	spec.CooldownPeriod = &d
	if got := cooldownPeriod(spec); got != d.Duration {
		t.Fatalf("expected %v, got %v", d.Duration, got)
	}
}

func TestResolveRedisConfig_AddrOnly(t *testing.T) {
	t.Parallel()

	cfg, err := resolveRedisConfig(t.Context(), nil, "default", autoscalingv1alpha1.RedisStreamScalerSpec{
		RedisAddr: "redis:6379",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.addr != "redis:6379" {
		t.Fatalf("addr: got %q", cfg.addr)
	}
}

func TestResolveRedisConfig_MissingAddr(t *testing.T) {
	t.Parallel()

	_, err := resolveRedisConfig(t.Context(), nil, "default", autoscalingv1alpha1.RedisStreamScalerSpec{})
	if err == nil {
		t.Fatal("expected error for missing redis address")
	}
}

func TestRedisConnConfigCacheKey(t *testing.T) {
	t.Parallel()

	a := redisConnConfig{addr: "h:6379", password: "x"}
	b := redisConnConfig{addr: "h:6379", password: "y"}
	if a.cacheKey() == b.cacheKey() {
		t.Fatal("expected different cache keys for different passwords")
	}
}

func TestReadSecretKey_NilRef(t *testing.T) {
	t.Parallel()

	_, err := readSecretKey(t.Context(), nil, "ns", nil)
	if err == nil {
		t.Fatal("expected error")
	}
}

// Ensure SecretKeySelector compiles with corev1 types used in API.
var _ = corev1.SecretKeySelector{}
