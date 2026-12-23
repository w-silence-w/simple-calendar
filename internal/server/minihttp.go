package server

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxBodyBytes     = 1 << 20 // 1 MB
	maxKeepAliveReqs = 64
	idleConnTimeout  = 15 * time.Second
)

type Request struct {
	Method   string
	Path     string
	RawQuery string
	Query    url.Values
	Headers  map[string]string
	Body     []byte
	Context  context.Context
}

type Response struct {
	Status  int
	Headers map[string]string
	Body    []byte
}

func (r *Request) Header(key string) string {
	return r.Headers[strings.ToLower(key)]
}

func statusText(code int) string {
	switch code {
	case 200:
		return "OK"
	case 201:
		return "Created"
	case 204:
		return "No Content"
	case 400:
		return "Bad Request"
	case 403:
		return "Forbidden"
	case 404:
		return "Not Found"
	case 405:
		return "Method Not Allowed"
	case 413:
		return "Payload Too Large"
	case 500:
		return "Internal Server Error"
	case 502:
		return "Bad Gateway"
	default:
		return "Status"
	}
}

type miniHTTPServer struct {
	ln      net.Listener
	handler func(*Request) *Response
	mu      sync.Mutex
	closed  bool
	conns   map[net.Conn]struct{}
	ctx     context.Context
	cancel  context.CancelFunc
}

func newMiniHTTPServer(handler func(*Request) *Response) *miniHTTPServer {
	ctx, cancel := context.WithCancel(context.Background())
	return &miniHTTPServer{
		handler: handler,
		conns:   make(map[net.Conn]struct{}),
		ctx:     ctx,
		cancel:  cancel,
	}
}

func (m *miniHTTPServer) start() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	m.ln = ln
	m.mu.Unlock()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			m.mu.Lock()
			if m.closed {
				m.mu.Unlock()
				_ = conn.Close()
				return
			}
			m.conns[conn] = struct{}{}
			m.mu.Unlock()

			go m.serveConn(conn)
		}
	}()
	return "http://" + ln.Addr().String() + "/", nil
}

func (m *miniHTTPServer) close() error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	ln := m.ln
	m.cancel()
	conns := make([]net.Conn, 0, len(m.conns))
	for c := range m.conns {
		conns = append(conns, c)
	}
	m.mu.Unlock()

	var err error
	if ln != nil {
		err = ln.Close()
	}
	for _, c := range conns {
		_ = c.Close()
	}
	return err
}

func (m *miniHTTPServer) serveConn(conn net.Conn) {
	defer func() {
		m.mu.Lock()
		delete(m.conns, conn)
		m.mu.Unlock()
		_ = conn.Close()
	}()

	br := bufio.NewReaderSize(conn, 8192)
	for i := 0; i < maxKeepAliveReqs; i++ {
		_ = conn.SetReadDeadline(time.Now().Add(idleConnTimeout))
		req, keepAlive, err := readHTTPRequest(br, m.ctx)
		if err != nil {
			if errors.Is(err, errPayloadTooLarge) {
				_ = writeHTTPResponse(conn, &Response{
					Status:  413,
					Headers: map[string]string{"Content-Type": "application/json; charset=utf-8"},
					Body:    []byte(`{"error":"payload too large"}`),
				}, false)
			}
			return
		}
		resp := m.handler(req)
		if resp == nil {
			resp = &Response{Status: 500}
		}
		if i == maxKeepAliveReqs-1 {
			keepAlive = false
		}
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err := writeHTTPResponse(conn, resp, keepAlive); err != nil {
			return
		}
		if !keepAlive {
			return
		}
	}
}

var errPayloadTooLarge = errors.New("payload too large")

func readHTTPRequest(br *bufio.Reader, ctx context.Context) (*Request, bool, error) {
	reqLine, err := br.ReadString('\n')
	if err != nil {
		return nil, false, err
	}
	reqLine = strings.TrimRight(reqLine, "\r\n")
	parts := strings.SplitN(reqLine, " ", 3)
	if len(parts) < 2 {
		return nil, false, errors.New("malformed request line")
	}
	method := strings.ToUpper(strings.TrimSpace(parts[0]))
	target := strings.TrimSpace(parts[1])
	proto := "HTTP/1.1"
	if len(parts) == 3 {
		proto = strings.TrimSpace(parts[2])
	}

	headers := make(map[string]string)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, false, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(line[:colon]))
		v := strings.TrimSpace(line[colon+1:])
		headers[k] = v
	}

	var body []byte
	if clStr := headers["content-length"]; clStr != "" {
		cl, err := strconv.Atoi(clStr)
		if err != nil || cl < 0 {
			return nil, false, errors.New("invalid content-length")
		}
		if cl > maxBodyBytes {
			return nil, false, errPayloadTooLarge
		}
		if cl > 0 {
			body = make([]byte, cl)
			if _, err := io.ReadFull(br, body); err != nil {
				return nil, false, err
			}
		}
	} else if strings.EqualFold(headers["transfer-encoding"], "chunked") {
		var buf bytes.Buffer
		for {
			szLine, err := br.ReadString('\n')
			if err != nil {
				return nil, false, err
			}
			szLine = strings.TrimSpace(szLine)
			if semi := strings.IndexByte(szLine, ';'); semi >= 0 {
				szLine = szLine[:semi]
			}
			sz, err := strconv.ParseInt(szLine, 16, 64)
			if err != nil || sz < 0 {
				return nil, false, errors.New("invalid chunk size")
			}
			if sz == 0 {
				// consume trailing CRLF
				_, _ = br.ReadString('\n')
				break
			}
			if int64(buf.Len())+sz > maxBodyBytes {
				return nil, false, errPayloadTooLarge
			}
			if _, err := io.CopyN(&buf, br, sz); err != nil {
				return nil, false, err
			}
			_, _ = br.ReadString('\n')
		}
		body = buf.Bytes()
	}

	rawPath := target
	rawQuery := ""
	if qIdx := strings.IndexByte(target, '?'); qIdx >= 0 {
		rawPath = target[:qIdx]
		rawQuery = target[qIdx+1:]
	}
	if unesc, err := url.PathUnescape(rawPath); err == nil {
		rawPath = unesc
	}
	qv, _ := url.ParseQuery(rawQuery)

	keepAlive := proto == "HTTP/1.1"
	if connHdr := strings.ToLower(headers["connection"]); connHdr == "close" {
		keepAlive = false
	} else if connHdr == "keep-alive" {
		keepAlive = true
	}

	return &Request{
		Method:   method,
		Path:     rawPath,
		RawQuery: rawQuery,
		Query:    qv,
		Headers:  headers,
		Body:     body,
		Context:  ctx,
	}, keepAlive, nil
}

func writeHTTPResponse(w io.Writer, resp *Response, keepAlive bool) error {
	var buf bytes.Buffer
	status := resp.Status
	if status == 0 {
		status = 200
	}
	fmt.Fprintf(&buf, "HTTP/1.1 %d %s\r\n", status, statusText(status))
	hasCT := false
	for k, v := range resp.Headers {
		if strings.EqualFold(k, "Content-Type") {
			hasCT = true
		}
		if strings.EqualFold(k, "Content-Length") || strings.EqualFold(k, "Connection") || strings.EqualFold(k, "Cache-Control") {
			continue
		}
		fmt.Fprintf(&buf, "%s: %s\r\n", k, v)
	}
	if !hasCT && len(resp.Body) > 0 {
		buf.WriteString("Content-Type: application/octet-stream\r\n")
	}
	buf.WriteString("Cache-Control: no-store\r\n")
	fmt.Fprintf(&buf, "Content-Length: %d\r\n", len(resp.Body))
	if keepAlive {
		buf.WriteString("Connection: keep-alive\r\n\r\n")
	} else {
		buf.WriteString("Connection: close\r\n\r\n")
	}
	buf.Write(resp.Body)
	_, err := w.Write(buf.Bytes())
	return err
}
