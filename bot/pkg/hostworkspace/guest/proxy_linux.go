package guest

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

const (
	// proxyUser is the user name the proxy's word goes with.
	proxyUser = "garam"
	// headLimit is the longest head of a request the proxy port reads before it knows who sent it.
	headLimit = 64 << 10
	// headTime is how long a connection has to show the word.
	headTime = 30 * time.Second
)

// proxyAsksVariable tells an adapter that the run's proxy variables carry the proxy's word, which its
// harness and commands are given. The adapters spell it for themselves.
const proxyAsksVariable = "GARAM_BOT_PROXY_ASKS"

// unauthorizedAnswer is the body of the answer to a request without the word, so that the output of a
// program that cannot give it says why it failed.
const unauthorizedAnswer = "This proxy asks for the name and password in HTTP_PROXY. Run a program that " +
	"cannot give them with the proxy variables, upper and lower case, unset for that command.\n"

// proxyVariables are the variables that name the egress proxy to a program of the workspace.
var proxyVariables = []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"}

// askingProxy listens on a port of the kernel's choice for the egress proxy, with a word made now that a
// connection shows before anything is carried, and names both in the helper's environment, which what it
// starts inherits. The word is thereby on no command line and in no log.
func askingProxy() (net.Listener, string, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, "", err
	}
	word := rand.Text()
	url := "http://" + proxyUser + ":" + word + "@" + listener.Addr().String()
	for _, name := range proxyVariables {
		if err := os.Setenv(name, url); err != nil {
			return nil, "", errors.Join(err, listener.Close())
		}
	}

	if err := os.Setenv(proxyAsksVariable, "1"); err != nil {
		return nil, "", errors.Join(err, listener.Close())
	}

	return listener, "Basic " + base64.StdEncoding.EncodeToString([]byte(proxyUser+":"+word)), nil
}

// authorized reads conn's first request. Where it carries the credential want, it returns what the egress
// proxy is then sent first: the request's head and what was read beyond it. A later request on the
// connection is carried as it is: the connection has shown the word. Any other is answered 407 and ends
// with the connection, so that a client that asks first with nothing comes again with the word.
func authorized(conn net.Conn, want string) (io.Reader, error) {
	if err := conn.SetReadDeadline(time.Now().Add(headTime)); err != nil {
		return nil, err
	}
	reader := bufio.NewReader(conn)
	head, err := readHead(reader)
	if err != nil {
		return nil, err
	}
	request, err := http.ReadRequest(bufio.NewReader(bytes.NewReader(head)))
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(request.Header.Get("Proxy-Authorization")), []byte(want)) != 1 {
		_, err := io.WriteString(conn, "HTTP/1.1 407 Proxy Authentication Required\r\n"+
			"Proxy-Authenticate: Basic realm=\"garam\"\r\nContent-Type: text/plain\r\nContent-Length: "+
			strconv.Itoa(len(unauthorizedAnswer))+"\r\nConnection: close\r\n\r\n"+unauthorizedAnswer)
		return nil, errors.Join(errors.New("the connection did not show the proxy's word"), err)
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		return nil, err
	}

	return io.MultiReader(bytes.NewReader(head), reader), nil
}

// readHead reads a request's head, to the empty line that ends it.
func readHead(reader *bufio.Reader) ([]byte, error) {
	var head []byte
	for {
		line, err := reader.ReadSlice('\n')
		head = append(head, line...)
		if len(head) > headLimit {
			return nil, errors.New("the request's head is too long")
		}
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
		case err != nil:
			return nil, err
		case len(bytes.TrimRight(line, "\r\n")) == 0:
			return head, nil
		}
	}
}
