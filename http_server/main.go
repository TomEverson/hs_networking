package main

import (
	"bufio"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Request struct {
	Method  string
	URL     *URL
	Headers map[string]string
	Body    string
}

type URL struct {
	Path string
}

type Response struct {
	StatusCode int
	Headers    map[string]string
	Body       []byte
}

func (r *Response) AddStatusCode(code int) *Response {
	r.StatusCode = code
	return r
}

func (r *Response) AddHeader(key, value string) *Response {
	if r.Headers == nil {
		r.Headers = make(map[string]string)
	}
	r.Headers[key] = value
	return r
}

func (r *Response) AddBody(body []byte) *Response {
	r.Body = body
	return r
}

func (r *Response) String() string {
	statusText := map[int]string{
		200: "OK",
		201: "Created",
		404: "Not Found",
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("HTTP/1.1 %d %s\r\n", r.StatusCode, statusText[r.StatusCode]))

	for key, value := range r.Headers {
		sb.WriteString(fmt.Sprintf("%s: %s\r\n", key, value))
	}

	sb.WriteString("\r\n")

	return sb.String()
}

func parseRequest(conn net.Conn) (*Request, error) {
	reader := bufio.NewReader(conn)

	requestLine, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}

	parts := strings.Split(strings.TrimSpace(requestLine), " ")
	if len(parts) < 3 {
		return nil, fmt.Errorf("invalid request line")
	}

	req := &Request{
		Method:  parts[0],
		URL:     &URL{Path: parts[1]},
		Headers: make(map[string]string),
	}

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}

		line = strings.TrimSpace(line)
		if line == "" {
			break
		}

		headerParts := strings.SplitN(line, ": ", 2)
		if len(headerParts) == 2 {
			req.Headers[strings.ToLower(headerParts[0])] = headerParts[1]
		}
	}

	if contentLength, ok := req.Headers["content-length"]; ok {
		length, err := strconv.Atoi(contentLength)
		if err == nil && length > 0 {
			body := make([]byte, length)
			_, err = reader.Read(body)
			if err != nil {
				return nil, err
			}
			req.Body = string(body)
		}
	}

	return req, nil
}

func handleRequest(req *Request, directory string) *Response {
	resp := &Response{
		Headers: make(map[string]string),
	}

	switch {
	case req.URL.Path == "/":
		resp.AddStatusCode(200)

	case strings.HasPrefix(req.URL.Path, "/echo/"):
		echoStr := strings.TrimPrefix(req.URL.Path, "/echo/")
		resp.AddStatusCode(200).
			AddHeader("Content-Type", "text/plain").
			AddHeader("Content-Length", strconv.Itoa(len(echoStr))).
			AddBody([]byte(echoStr))

	case req.URL.Path == "/user-agent":
		userAgent := req.Headers["user-agent"]
		resp.AddStatusCode(200).
			AddHeader("Content-Type", "text/plain").
			AddHeader("Content-Length", strconv.Itoa(len(userAgent))).
			AddBody([]byte(userAgent))

	case strings.HasPrefix(req.URL.Path, "/files/"):
		if directory == "" {
			fmt.Println("Error: No directory specified")
			resp.AddStatusCode(404)
			break
		}

		filename := strings.TrimPrefix(req.URL.Path, "/files/")
		fullPath := filepath.Join(directory, filename)

		fmt.Printf("Directory: %s, Filename: %s, FullPath: %s\n", directory, filename, fullPath)

		if req.Method == "GET" {
			b, err := os.ReadFile(fullPath)
			if err != nil {
				fmt.Printf("Error reading file: %v\n", err)
				resp.AddStatusCode(404)
				break
			}

			fmt.Printf("Successfully read file, size: %d bytes\n", len(b))
			resp.AddStatusCode(200).
				AddHeader("Content-Type", "application/octet-stream").
				AddHeader("Content-Length", strconv.Itoa(len(b))).
				AddBody(b)

		} else if req.Method == "POST" {
			err := os.WriteFile(fullPath, []byte(req.Body), 0644)
			if err != nil {
				fmt.Printf("Error writing file: %v\n", err)
				resp.AddStatusCode(404)
				break
			}
			resp.AddStatusCode(201)
		}

	default:
		resp.AddStatusCode(404)
	}

	return resp
}

func handleConnection(conn net.Conn, directory string) {
	defer conn.Close()

	req, err := parseRequest(conn)
	if err != nil {
		fmt.Println("Error parsing request:", err)
		return
	}

	resp := handleRequest(req, directory)

	conn.Write([]byte(resp.String()))
	if len(resp.Body) > 0 {
		conn.Write(resp.Body)
	}
}

func main() {
	directory := flag.String("directory", "", "Directory to serve files from")
	flag.Parse()

	listener, err := net.Listen("tcp", "0.0.0.0:4221")
	if err != nil {
		fmt.Println("Failed to bind to port 4221")
		os.Exit(1)
	}
	defer listener.Close()

	fmt.Println("Server listening on port 4221")

	for {
		conn, err := listener.Accept()
		if err != nil {
			fmt.Println("Error accepting connection:", err)
			continue
		}

		go handleConnection(conn, *directory)
	}
}
