package routeros

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/go-routeros/routeros/v3"
	"github.com/go-routeros/routeros/v3/proto"
)

type ApiClient struct {
	ctx       context.Context
	HostURL   string
	Username  string
	Password  string
	Transport TransportType
	extra     *ExtraParams
	// timeout limits the wait for a reply, zero waits forever.
	timeout time.Duration
	*routeros.Client
}

var (
	errApiTimeout          = errors.New("RouterOS API timeout")
	errApiConnectionClosed = errors.New("RouterOS API connection closed before the reply")

	apiMethodName = map[crudMethod]string{
		crudCreate:      "/add",
		crudRead:        "/print",
		crudUpdate:      "/set",
		crudDelete:      "/remove",
		crudPost:        "/set",
		crudImport:      "/import",
		crudSign:        "/sign",
		crudSignViaScep: "/add-scep",
		crudRemove:      "/remove",
		crudRevoke:      "/issued-revoke",
		crudMove:        "/move",
		crudStart:       "/start",
		crudStop:        "/stop",
		crudGenerateKey: "/generate-key",
		crudCommand:     "",
	}
)

func (c *ApiClient) GetExtraParams() *ExtraParams {
	return c.extra
}

func (c *ApiClient) GetTransport() TransportType {
	return c.Transport
}

// run sends a command and waits for its reply, for no longer than the client's timeout.
func (c *ApiClient) run(cmd []string) (*routeros.Reply, error) {
	var resp *routeros.Reply
	err := withTimeout(c.timeout, func() (err error) {
		resp, err = runCommand(c.Client, cmd)
		return
	})
	if errors.Is(err, errApiTimeout) {
		// The reply is abandoned, and resp may still be written to. The command may have been applied.
		return nil, fmt.Errorf("%w: no reply to %v within %v", err, cmd[0], c.timeout)
	}
	return resp, err
}

// runCommand does the work of routeros.Client.RunArgs, which must not be used with an asynchronous
// client: it registers the request's tag only after sending the request, so a reply that arrives in
// between is discarded and the caller waits forever. ListenArgs registers the tag first.
// https://github.com/go-routeros/routeros/blob/v3.0.1/run.go
func runCommand(client *routeros.Client, cmd []string) (*routeros.Reply, error) {
	listen, err := client.ListenArgs(cmd)
	if err != nil {
		return nil, err
	}

	var sentences []*proto.Sentence
	for sentence := range listen.Chan() {
		sentences = append(sentences, sentence)
	}

	if err := listen.Err(); err != nil {
		return nil, err
	}

	switch {
	case listen.Done == nil:
		return nil, errApiConnectionClosed
	case listen.Done.Word == "!trap":
		// ListenArgs does not report interrupted commands as errors.
		return nil, &routeros.DeviceError{Sentence: listen.Done}
	}

	return &routeros.Reply{Re: sentences, Done: listen.Done}, nil
}

// withTimeout runs f, giving up on it after the timeout. f is not stopped, as the only way the API
// library offers to do that closes the connection that other requests are using.
func withTimeout(timeout time.Duration, f func() error) error {
	if timeout <= 0 {
		return f()
	}

	result := make(chan error, 1)
	go func() { result <- f() }()

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case err := <-result:
		return err
	case <-timer.C:
		return errApiTimeout
	}
}

func (c *ApiClient) SendRequest(method crudMethod, url *URL, item MikrotikItem, result interface{}) error {

	// https://help.mikrotik.com/docs/display/ROS/API
	// /interface/vlan/print + '?.id=*39' + '?type=vlan'
	cmd := url.GetApiCmd()
	// The first element is the Path
	cmd[0] += apiMethodName[method]

	// Marshal
	for fieldName, fieldValue := range item {
		cmd = append(cmd, fmt.Sprintf("=%s=%s", fieldName, fieldValue))
	}
	ColorizedDebug(c.ctx, "request body:  "+strings.Join(cmd, " "))

	resp, err := c.run(cmd)
	if err != nil {
		return err
	}

	ColorizedDebug(c.ctx, "response body: "+resp.String())

	if result == nil {
		return nil
	}

	// Unmarshal

	switch r := result.(type) {
	case *MikrotikItem:
		// Only ID returned.
		// !done @ [{`ret` `*7F`}]
		if len(resp.Re) == 0 {
			for k, v := range resp.Done.Map {
				(*r)[k] = v
			}
			break
		}

		// Fill in only one item.
		for k, v := range resp.Re[0].Map {
			(*r)[k] = v
		}
	case *[]MikrotikItem:
		// !re
		for _, sentence := range resp.Re {
			m := MikrotikItem{}
			for k, v := range sentence.Map {
				m[k] = v
			}
			*r = append(*r, m)
		}

		// !done @ [] is empty...
	default:
		panic("[SendRequest] type " + reflect.TypeOf(result).String() + " is not supported for API response unmarshaling.")
	}

	return nil
}
