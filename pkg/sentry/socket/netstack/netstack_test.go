// Copyright 2026 The gVisor Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package netstack

import (
	"io"
	"testing"

	"gvisor.dev/gvisor/pkg/sentry/ktime"
	"gvisor.dev/gvisor/pkg/sentry/socket"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/usermem"
	"gvisor.dev/gvisor/pkg/waiter"
)

// shortWriteEndpoint reads the entire payloader on the first write but accepts
// only a prefix, as allowed by tcpip.WriteOptions.Atomic == false. If the
// prefix is empty, it returns ErrWouldBlock, like a raw endpoint with a full
// send buffer.
type shortWriteEndpoint struct {
	tcpip.Endpoint
	accepted  int64
	retried   bool
	remainder string
}

func (ep *shortWriteEndpoint) Write(p tcpip.Payloader, _ tcpip.WriteOptions) (int64, tcpip.Error) {
	b, err := io.ReadAll(p)
	if err != nil || len(b) == 0 {
		return 0, &tcpip.ErrBadBuffer{}
	}
	if !ep.retried {
		ep.retried = true
		if ep.accepted == 0 {
			return 0, &tcpip.ErrWouldBlock{}
		}
		return ep.accepted, nil
	}
	ep.remainder = string(b)
	return int64(len(b)), nil
}

func TestSendMsgRetryOffset(t *testing.T) {
	const data = "abcdef"
	for _, accepted := range []int64{0, 2} {
		ep := &shortWriteEndpoint{accepted: accepted}
		s := sock{Endpoint: ep, Queue: &waiter.Queue{}}
		// The immediate retry after registration completes without blocking.
		n, err := s.SendMsg(nil, usermem.BytesIOSequence([]byte(data)), nil, 0, false, ktime.ZeroTime, socket.ControlMessages{})
		if n != len(data) || err != nil || ep.remainder != data[accepted:] {
			t.Errorf("after accepting %d, SendMsg = (%d, %v), retried %q, want (%d, nil), %q", accepted, n, err, ep.remainder, len(data), data[accepted:])
		}
	}
}
