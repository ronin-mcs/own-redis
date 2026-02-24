package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Item представляет значение в базе данных с опциональным временем истечения.
type Item struct {
	Value      string
	Expiration int64 // Наносекунды Unix. 0 означает отсутствие лимита.
}

// Store — потокобезопасное хранилище key-value.
type Store struct {
	mu   sync.RWMutex
	data map[string]Item
}

func NewStore() *Store {
	return &Store{
		data: make(map[string]Item),
	}
}

func (s *Store) Set(key, value string, ttlMs int64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var exp int64
	if ttlMs > 0 {
		exp = time.Now().Add(time.Duration(ttlMs) * time.Millisecond).UnixNano()
	}

	s.data[strings.ToLower(key)] = Item{
		Value:      value,
		Expiration: exp,
	}
}

func (s *Store) Get(key string) (string, bool) {
	s.mu.RLock()
	item, ok := s.data[strings.ToLower(key)]
	s.mu.RUnlock()

	if !ok {
		return "", false
	}

	// Проверка TTL
	if item.Expiration > 0 && time.Now().UnixNano() > item.Expiration {
		s.mu.Lock()
		delete(s.data, strings.ToLower(key))
		s.mu.Unlock()
		return "", false
	}

	return item.Value, true
}

func main() {
	port := flag.Int("port", 8080, "Port number")
	help := flag.Bool("help", false, "Show help")
	flag.Parse()

	if *help {
		fmt.Print("Own Redis\n\nUsage:\n  own-redis [--port <N>]\n  own-redis --help\n\nOptions:\n  --help       Show this screen.\n  --port N     Port number.\n")
		return
	}

	addr, err := net.ResolveUDPAddr("udp", fmt.Sprintf(":%d", *port))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error resolving address: %v\n", err)
		os.Exit(1)
	}

	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error listening: %v\n", err)
		os.Exit(1)
	}
	defer conn.Close()

	store := NewStore()
	buffer := make([]byte, 4096)

	for {
		n, remoteAddr, err := conn.ReadFromUDP(buffer)
		if err != nil {
			continue
		}

		request := strings.TrimSpace(string(buffer[:n]))
		if request == "" {
			continue
		}

		response := handleCommand(request, store)
		conn.WriteToUDP([]byte(response+"\n"), remoteAddr)
	}
}

func handleCommand(rawCmd string, store *Store) string {
	parts := strings.Fields(rawCmd)
	if len(parts) == 0 {
		return ""
	}

	command := strings.ToUpper(parts[0])

	switch command {
	case "PING":
		return "PONG"

	case "SET":
		// Минимальный формат: SET key val (3 аргумента)
		if len(parts) < 3 {
			return "(error) ERR wrong number of arguments for 'SET' command"
		}

		key := parts[1]
		var val string
		var ttl int64 = 0

		// Обработка PX
		pxIdx := -1
		for i, p := range parts {
			if strings.ToUpper(p) == "PX" {
				pxIdx = i
				break
			}
		}

		if pxIdx != -1 {
			if pxIdx+1 >= len(parts) {
				return "(error) ERR wrong number of arguments for 'SET' command"
			}
			ms, err := strconv.ParseInt(parts[pxIdx+1], 10, 64)
			if err != nil || ms <= 0 {
				return "(error) ERR value is not an integer or out of range"
			}
			ttl = ms
			val = strings.Join(parts[2:pxIdx], " ")
		} else {
			val = strings.Join(parts[2:], " ")
		}

		store.Set(key, val, ttl)
		return "OK"

	case "GET":
		if len(parts) != 2 {
			return "(error) ERR wrong number of arguments for 'GET' command"
		}
		val, found := store.Get(parts[1])
		if !found {
			return "(nil)"
		}
		return val

	default:
		return fmt.Sprintf("(error) ERR unknown command '%s'", command)
	}
}
