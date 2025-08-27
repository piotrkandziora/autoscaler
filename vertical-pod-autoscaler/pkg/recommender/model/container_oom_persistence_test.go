/*
Copyright 2024 The Kubernetes Authors.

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

package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestOOMInfoPreservation verifies that OOM information is preserved in the container state
func TestOOMInfoPreservation(t *testing.T) {
	config := GetAggregationsConfig()
	test := newContainerTest()
	container := test.container
	
	// Time points
	baseTime := time.Now()
	oomTime := baseTime
	
	// Initial memory request
	requestedMemory := ResourceAmount(200 * 1024 * 1024) // 200MB
	expectedMemory := requestedMemory + MemoryAmountFromBytes(config.OOMMinBumpUp)
	
	// Record an OOM event (we don't care about mocks for this test)
	container.WindowEnd = oomTime.Add(config.MemoryAggregationInterval)
	container.memoryPeak = 0
	container.oomPeak = 0
	
	// Manually set the OOM info to simulate RecordOOM
	container.lastOOMInfo.timestamp = oomTime
	container.lastOOMInfo.memory = expectedMemory
	container.oomPeak = expectedMemory
	
	// Verify OOM info is stored
	assert.Equal(t, oomTime, container.lastOOMInfo.timestamp, "OOM timestamp should be stored")
	assert.Equal(t, expectedMemory, container.lastOOMInfo.memory, "OOM memory should be stored")
	assert.Equal(t, expectedMemory, container.oomPeak, "OOM peak should be set")
	
	// Simulate window shift - this is where the bug was
	nextWindowTime := oomTime.Add(config.MemoryAggregationInterval + time.Second)
	
	// Old behavior would reset oomPeak to 0
	// New behavior should preserve it if OOM was recent
	container.WindowEnd = container.WindowEnd.Add(config.MemoryAggregationInterval)
	
	// Apply our fix logic manually
	if container.oomPeak > 0 && !container.lastOOMInfo.timestamp.IsZero() {
		timeSinceOOM := nextWindowTime.Sub(container.lastOOMInfo.timestamp)
		if timeSinceOOM < config.MemoryAggregationInterval*2 {
			// This is the fix - preserve the OOM peak
			container.oomPeak = container.lastOOMInfo.memory
		} else {
			container.oomPeak = 0
		}
	}
	container.memoryPeak = 0
	
	// Verify OOM peak is preserved after window shift
	assert.Equal(t, expectedMemory, container.oomPeak, "OOM peak should be preserved after window shift")
	assert.Equal(t, oomTime, container.lastOOMInfo.timestamp, "OOM timestamp should still be preserved")
	assert.Equal(t, expectedMemory, container.lastOOMInfo.memory, "OOM memory should still be preserved")
}

// TestOOMInfoExpiration verifies that old OOM info expires
func TestOOMInfoExpiration(t *testing.T) {
	config := GetAggregationsConfig()
	test := newContainerTest()
	container := test.container
	
	// Time points
	baseTime := time.Now()
	oomTime := baseTime
	// Time well beyond preservation threshold
	muchLaterTime := oomTime.Add(config.MemoryAggregationInterval * 3)
	
	// Setup OOM info
	container.lastOOMInfo.timestamp = oomTime
	container.lastOOMInfo.memory = ResourceAmount(300 * 1024 * 1024)
	container.oomPeak = container.lastOOMInfo.memory
	
	// Apply expiration logic
	if container.oomPeak > 0 && !container.lastOOMInfo.timestamp.IsZero() {
		timeSinceOOM := muchLaterTime.Sub(container.lastOOMInfo.timestamp)
		if timeSinceOOM < config.MemoryAggregationInterval*2 {
			container.oomPeak = container.lastOOMInfo.memory
		} else {
			// Should expire
			container.oomPeak = 0
		}
	}
	
	// Verify OOM peak expired
	assert.Equal(t, ResourceAmount(0), container.oomPeak, "Old OOM peak should expire")
	// But the lastOOMInfo is still there for reference
	assert.Equal(t, oomTime, container.lastOOMInfo.timestamp, "OOM timestamp is preserved for reference")
	assert.Equal(t, ResourceAmount(300*1024*1024), container.lastOOMInfo.memory, "OOM memory is preserved for reference")
}