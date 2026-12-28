package standalone

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
)

// ProbeConn returns a ServerProbe (see WithServerPolling) that reports
// whether cc is connected to its server, connecting it if it is idle. If cc
// is waiting to try connecting again, the probe reports the server as down
// and makes cc try again now, so the next probe sees whether that worked.
func ProbeConn(cc *grpc.ClientConn) ServerProbe {
	return func(ctx context.Context) error {
		for {
			state := cc.GetState()
			switch state {
			case connectivity.Ready:
				return nil
			case connectivity.Shutdown:
				return errors.New("connection is closed")
			case connectivity.Idle:
				cc.Connect()
			case connectivity.TransientFailure:
				// gRPC keeps reporting this state until a connection
				// attempt works, so there's no point waiting for a change.
				// Have it try again now, rather than when its backoff
				// ends, so that the next check sees whether that worked.
				cc.ResetConnectBackoff()
				return errors.New("can't connect to the server")
			}
			if !cc.WaitForStateChange(ctx, state) {
				return fmt.Errorf("server didn't answer in time (connection is %s)", state)
			}
		}
	}
}
