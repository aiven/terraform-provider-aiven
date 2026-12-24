package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Probe the language server itself. In particular, an SDKv2 id can appear
// as an optional input in completion although Terraform rejects it.
type completion struct {
	Label, Detail string
	Documentation json.RawMessage
}

func (r revision) complete(program, src string) (map[string]completion, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := r.command(ctx, program, "serve")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		_ = in.Close()
		cancel()
		_ = cmd.Wait()
	}()
	srv := languageServer{in: in, out: bufio.NewReader(out)}
	uri := (&url.URL{Scheme: "file", Path: filepath.ToSlash(cmd.Dir)}).String()
	folder := message{"uri": uri, "name": "module"}
	if _, err := srv.call("initialize", message{
		"processId": os.Getpid(), "rootUri": uri, "workspaceFolders": []message{folder},
		"capabilities": message{"textDocument": message{"completion": message{
			"completionItem": message{"snippetSupport": true, "documentationFormat": []string{"markdown"}},
		}}},
	}); err != nil {
		return nil, err
	}
	if err := srv.send(message{"method": "initialized", "params": message{}}); err != nil {
		return nil, err
	}
	file := uri + "/main.tf"
	doc := message{"uri": file, "version": 1, "languageId": "terraform", "text": src}
	if err := srv.send(message{"method": "textDocument/didOpen", "params": message{"textDocument": doc}}); err != nil {
		return nil, err
	}
	// Loading provider schemas is asynchronous. Generic meta-arguments alone
	// are not evidence that the resource's completion list has loaded.
	for ctx.Err() == nil {
		result, err := srv.call("textDocument/completion", message{
			"textDocument": message{"uri": file},
			"position":     message{"line": strings.Count(src, "\n") - 2, "character": 2},
		})
		if err != nil {
			return nil, err
		}
		var list struct {
			Items        []completion
			IsIncomplete bool
		}
		if err := json.Unmarshal(result, &list); err != nil {
			if err := json.Unmarshal(result, &list.Items); err != nil {
				return nil, err
			}
		}
		items := map[string]completion{}
		for _, item := range list.Items {
			if r.block().Attributes[item.Label] != nil || r.block().NestedBlocks[item.Label] != nil {
				items[item.Label] = item
			}
		}
		if len(items) > 0 && !list.IsIncomplete {
			_, _ = srv.call("shutdown", nil)
			_ = srv.send(message{"method": "exit"})
			return items, nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	return nil, ctx.Err()
}

type message map[string]any

type languageServer struct {
	in  io.Writer
	out *bufio.Reader
	id  int
}

func (s *languageServer) send(msg message) error {
	msg["jsonrpc"] = "2.0"
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(s.in, "Content-Length: %d\r\n\r\n%s", len(data), data)
	return err
}

// One request at a time. Ignore notifications and acknowledge server requests.
func (s *languageServer) call(method string, params message) (json.RawMessage, error) {
	s.id++
	if err := s.send(message{"method": method, "params": params, "id": s.id}); err != nil {
		return nil, err
	}
	for {
		size := 0
		for {
			header, err := s.out.ReadString('\n')
			if err != nil {
				return nil, err
			}
			if header == "\r\n" {
				break
			}
			if strings.HasPrefix(header, "Content-Length:") {
				if _, err := fmt.Sscanf(header, "Content-Length: %d", &size); err != nil {
					return nil, err
				}
			}
		}
		if size < 1 || size > 16<<20 {
			return nil, fmt.Errorf("invalid language server message size %d", size)
		}
		var reply struct {
			ID, Result, Error json.RawMessage
			Method            string
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(s.out, body); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &reply); err != nil {
			return nil, err
		}
		if reply.Method != "" {
			if reply.ID != nil {
				if err := s.send(message{"id": reply.ID, "result": nil}); err != nil {
					return nil, err
				}
			}
			continue
		}
		if string(reply.ID) != fmt.Sprint(s.id) || reply.Error != nil {
			return nil, fmt.Errorf("unexpected response to %s", method)
		}
		return reply.Result, nil
	}
}
