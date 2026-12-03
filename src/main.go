package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
)

const (
	stockfishPath = "/opt/stockfish/stockfish"
	defaultDepth  = 15
	defaultTime   = 1000 // milliseconds
	defaultMultiPV = 1
)

var (
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}
)

// StockfishEngine manages a single Stockfish process
type StockfishEngine struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Scanner
	mu     sync.Mutex
	ready  bool
	alive  bool
}

// NewStockfishEngine creates and initializes a new Stockfish engine
func NewStockfishEngine() (*StockfishEngine, error) {
	cmd := exec.Command(stockfishPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start stockfish: %w", err)
	}

	engine := &StockfishEngine{
		cmd:    cmd,
		stdin:  stdin,
		stdout: bufio.NewScanner(stdout),
		ready:  false,
	}

	// Initialize UCI
	if err := engine.initUCI(); err != nil {
		engine.Close()
		return nil, err
	}

	return engine, nil
}

func (e *StockfishEngine) initUCI() error {
	e.alive = true
	// Send UCI command
	if _, err := e.stdin.Write([]byte("uci\n")); err != nil {
		e.alive = false
		return fmt.Errorf("send uci: %w", err)
	}

	// Wait for uciok
	for e.stdout.Scan() {
		line := e.stdout.Text()
		if line == "uciok" {
			break
		}
	}

	// Set options for better performance
	commands := []string{
		"setoption name Threads value 1",
		"setoption name Hash value 128",
		"ucinewgame",
	}
	for _, cmd := range commands {
		if _, err := e.stdin.Write([]byte(cmd + "\n")); err != nil {
			e.alive = false
			return fmt.Errorf("send %s: %w", cmd, err)
		}
	}

	// Wait for readyok
	if _, err := e.stdin.Write([]byte("isready\n")); err != nil {
		e.alive = false
		return fmt.Errorf("send isready: %w", err)
	}
	for e.stdout.Scan() {
		line := e.stdout.Text()
		if line == "readyok" {
			e.ready = true
			return nil
		}
	}
	e.alive = false
	return fmt.Errorf("engine not ready")
}

// AnalyzePosition analyzes a position and returns evaluation
func (e *StockfishEngine) AnalyzePosition(fen string, depth, movetime, multipv int) (map[string]interface{}, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.ready || !e.alive {
		return nil, fmt.Errorf("engine not ready")
	}

	// Set MultiPV option if needed
	if multipv > 1 {
		if _, err := e.stdin.Write([]byte(fmt.Sprintf("setoption name MultiPV value %d\n", multipv))); err != nil {
			e.alive = false
			return nil, fmt.Errorf("set multipv: %w", err)
		}
	} else if multipv == 1 {
		// Reset to default
		if _, err := e.stdin.Write([]byte("setoption name MultiPV value 1\n")); err != nil {
			e.alive = false
			return nil, fmt.Errorf("reset multipv: %w", err)
		}
	}

	// Set position
	positionCmd := fmt.Sprintf("position fen %s\n", fen)
	if _, err := e.stdin.Write([]byte(positionCmd)); err != nil {
		e.alive = false
		return nil, fmt.Errorf("set position: %w", err)
	}

	// Build go command
	goCmd := "go"
	if depth > 0 {
		goCmd += fmt.Sprintf(" depth %d", depth)
	}
	if movetime > 0 {
		goCmd += fmt.Sprintf(" movetime %d", movetime)
	}
	goCmd += "\n"

	if _, err := e.stdin.Write([]byte(goCmd)); err != nil {
		e.alive = false
		return nil, fmt.Errorf("send go: %w", err)
	}

	// Parse output
	result := make(map[string]interface{})
	bestMove := ""
	ponderMove := ""
	evaluations := make([]map[string]interface{}, 0)

	for e.stdout.Scan() {
		line := e.stdout.Text()
		
		// Parse bestmove
		if strings.HasPrefix(line, "bestmove ") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				bestMove = parts[1]
			}
			if len(parts) >= 4 && parts[2] == "ponder" {
				ponderMove = parts[3]
			}
			break
		}

		// Parse info lines for evaluation
		if strings.HasPrefix(line, "info ") {
			eval := parseInfoLine(line)
			if eval != nil {
				evaluations = append(evaluations, eval)
			}
		}
	}

	// Check if scanner encountered an error (engine died)
	if err := e.stdout.Err(); err != nil {
		e.alive = false
		return nil, fmt.Errorf("engine output error: %w", err)
	}

	result["best_move"] = bestMove
	result["ponder"] = ponderMove
	result["evaluations"] = evaluations

	return result, nil
}

func (e *StockfishEngine) IsAlive() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.alive && e.ready
}

func parseInfoLine(line string) map[string]interface{} {
	fields := strings.Fields(line)
	eval := make(map[string]interface{})
	
	for i, field := range fields {
		switch field {
		case "depth":
			if i+1 < len(fields) {
				if d, err := strconv.Atoi(fields[i+1]); err == nil {
					eval["depth"] = d
				}
			}
		case "seldepth":
			if i+1 < len(fields) {
				if d, err := strconv.Atoi(fields[i+1]); err == nil {
					eval["seldepth"] = d
				}
			}
		case "multipv":
			if i+1 < len(fields) {
				if d, err := strconv.Atoi(fields[i+1]); err == nil {
					eval["multipv"] = d
				}
			}
		case "score":
			if i+1 < len(fields) {
				scoreType := fields[i+1]
				if scoreType == "cp" && i+2 < len(fields) {
					if cp, err := strconv.Atoi(fields[i+2]); err == nil {
						eval["score_cp"] = cp
						eval["score_type"] = "cp"
					}
				} else if scoreType == "mate" && i+2 < len(fields) {
					if mate, err := strconv.Atoi(fields[i+2]); err == nil {
						eval["score_mate"] = mate
						eval["score_type"] = "mate"
					}
				}
			}
		case "nodes":
			if i+1 < len(fields) {
				if n, err := strconv.ParseInt(fields[i+1], 10, 64); err == nil {
					eval["nodes"] = n
				}
			}
		case "nps":
			if i+1 < len(fields) {
				if n, err := strconv.ParseInt(fields[i+1], 10, 64); err == nil {
					eval["nps"] = n
				}
			}
		case "tbhits":
			if i+1 < len(fields) {
				if n, err := strconv.ParseInt(fields[i+1], 10, 64); err == nil {
					eval["tbhits"] = n
				}
			}
		case "time":
			if i+1 < len(fields) {
				if t, err := strconv.ParseInt(fields[i+1], 10, 64); err == nil {
					eval["time_ms"] = t
				}
			}
		case "pv":
			pv := strings.Join(fields[i+1:], " ")
			eval["pv"] = pv
		}
	}

	if len(eval) > 0 {
		return eval
	}
	return nil
}

func (e *StockfishEngine) Close() error {
	if e.stdin != nil {
		e.stdin.Write([]byte("quit\n"))
		e.stdin.Close()
	}
	if e.cmd != nil && e.cmd.Process != nil {
		return e.cmd.Wait()
	}
	return nil
}

// EnginePool manages multiple Stockfish engines for concurrent requests
type EnginePool struct {
	engines chan *StockfishEngine
	size    int
	mu      sync.Mutex
}

func NewEnginePool(size int) (*EnginePool, error) {
	pool := &EnginePool{
		engines: make(chan *StockfishEngine, size),
		size:    size,
	}

	for i := 0; i < size; i++ {
		engine, err := NewStockfishEngine()
		if err != nil {
			// Close already created engines
			close(pool.engines)
			for eng := range pool.engines {
				eng.Close()
			}
			return nil, fmt.Errorf("create engine %d: %w", i, err)
		}
		pool.engines <- engine
	}

	return pool, nil
}

func (p *EnginePool) Get() *StockfishEngine {
	engine := <-p.engines
	// Check if engine is still alive, recreate if not
	if !engine.IsAlive() {
		log.Printf("Engine died, recreating...")
		newEngine, err := NewStockfishEngine()
		if err != nil {
			log.Printf("Failed to recreate engine: %v", err)
			return engine // Return dead engine, will fail in handler
		}
		return newEngine
	}
	return engine
}

func (p *EnginePool) Put(engine *StockfishEngine) {
	p.engines <- engine
}

func (p *EnginePool) Close() {
	close(p.engines)
	for engine := range p.engines {
		engine.Close()
	}
}

// Request/Response types
type AnalyzeRequest struct {
	FEN     string `json:"fen"`
	Depth   int    `json:"depth,omitempty"`
	Time    int    `json:"time,omitempty"`     // milliseconds
	MultiPV int    `json:"multipv,omitempty"`
}

type AnalyzeResponse struct {
	FEN         string                   `json:"fen"`
	BestMove    string                   `json:"best_move,omitempty"`
	Ponder      string                   `json:"ponder,omitempty"`
	Evaluations []map[string]interface{} `json:"evaluations,omitempty"`
	Error       string                   `json:"error,omitempty"`
}

type HealthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	Engines int    `json:"engines"`
}

// Server holds the HTTP server and engine pool
type Server struct {
	pool        *EnginePool
	router      *mux.Router
	redisClient *redis.Client
}

func NewServer(poolSize int) (*Server, error) {
	pool, err := NewEnginePool(poolSize)
	if err != nil {
		return nil, err
	}

	redisClient := redis.NewClient(&redis.Options{
		Addr: "10.1.2.100:6379",
	})

	s := &Server{
		pool:        pool,
		router:      mux.NewRouter(),
		redisClient: redisClient,
	}
	s.setupRoutes()
	return s, nil
}

func (s *Server) setupRoutes() {
	s.router.HandleFunc("/", s.docsHandler).Methods("GET")
	s.router.HandleFunc("/health", s.healthHandler).Methods("GET")
	s.router.HandleFunc("/api/v1/analyze", s.analyzeHandler).Methods("POST")
	s.router.HandleFunc("/api/v1/evaluate", s.evaluateHandler).Methods("POST")
	s.router.HandleFunc("/ws", s.wsHandler)
}

func (s *Server) getCache(ctx context.Context, fen string, depth, multipv int) (*AnalyzeResponse, error) {
	hash := sha256.Sum256([]byte(fen))
	key := fmt.Sprintf("eval:%s:%d:%d", hex.EncodeToString(hash[:]), depth, multipv)
	data, err := s.redisClient.Get(ctx, key).Result()
	if err != nil {
		return nil, err
	}
	var resp AnalyzeResponse
	if err := json.Unmarshal([]byte(data), &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (s *Server) setCache(ctx context.Context, fen string, depth, multipv int, resp *AnalyzeResponse) error {
	hash := sha256.Sum256([]byte(fen))
	key := fmt.Sprintf("eval:%s:%d:%d", hex.EncodeToString(hash[:]), depth, multipv)
	data, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	return s.redisClient.Set(ctx, key, data, 7*24*time.Hour).Err()
}

func (s *Server) docsHandler(w http.ResponseWriter, r *http.Request) {
	docs := map[string]interface{}{
		"name":        "Stockfish REST API",
		"version":     "1.0.0",
		"description": "Stockfish chess engine analysis API",
		"endpoints": map[string]interface{}{
			"GET /":               "This documentation",
			"GET /health":         "Health check",
			"POST /api/v1/analyze": "Analyze a position",
			"POST /api/v1/evaluate": "Evaluate a position (alias)",
			"WS  /ws":             "WebSocket for real-time analysis",
		},
		"analyze_request": map[string]interface{}{
			"fen":     "string (required) - FEN position",
			"depth":   "int (optional) - Search depth (default: 15)",
			"time":    "int (optional) - Search time in ms (default: 1000)",
			"multipv": "int (optional) - Number of lines (default: 1, max: 10)",
		},
		"analyze_response": map[string]interface{}{
			"fen":          "string - Input FEN",
			"best_move":    "string - Best move in UCI format",
			"ponder":       "string - Ponder move in UCI format",
			"evaluations":  "array - Evaluation at each depth",
		},
		"example": map[string]interface{}{
			"request": map[string]interface{}{
				"fen":     "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
				"depth":   15,
				"time":    1000,
				"multipv": 3,
			},
			"curl": `curl -X POST http://localhost/api/v1/analyze \
  -H "Content-Type: application/json" \
  -d '{"fen": "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "depth": 15, "multipv": 3}'`,
		},
	}
	writeJSON(w, http.StatusOK, docs)
}

func (s *Server) healthHandler(w http.ResponseWriter, r *http.Request) {
	resp := HealthResponse{
		Status:  "ok",
		Version: "1.0.0",
		Engines: s.pool.size,
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) analyzeHandler(w http.ResponseWriter, r *http.Request) {
	var req AnalyzeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, AnalyzeResponse{Error: "Invalid JSON"})
		return
	}

	if req.FEN == "" {
		writeJSON(w, http.StatusBadRequest, AnalyzeResponse{Error: "FEN is required"})
		return
	}

	// Validate FEN
	if !isValidFEN(req.FEN) {
		writeJSON(w, http.StatusBadRequest, AnalyzeResponse{Error: "Invalid FEN"})
		return
	}

	depth := req.Depth
	if depth <= 0 {
		depth = defaultDepth
	}

	movetime := req.Time
	if movetime <= 0 {
		movetime = defaultTime
	}

	multipv := req.MultiPV
	if multipv <= 0 {
		multipv = defaultMultiPV
	}
	if multipv > 10 {
		multipv = 10
	}

	// Check cache
	ctx := r.Context()
	if cached, err := s.getCache(ctx, req.FEN, depth, multipv); err == nil {
		writeJSON(w, http.StatusOK, cached)
		return
	}

	engine := s.pool.Get()
	defer s.pool.Put(engine)

	analysisCtx, cancel := context.WithTimeout(ctx, time.Duration(movetime+5000)*time.Millisecond)
	defer cancel()

	type result struct {
		resp *AnalyzeResponse
		err  error
	}
	resultChan := make(chan result, 1)

	go func() {
		analysis, err := engine.AnalyzePosition(req.FEN, depth, movetime, multipv)
		if err != nil {
			resultChan <- result{nil, err}
			return
		}

		resp := &AnalyzeResponse{
			FEN:         req.FEN,
			BestMove:    getString(analysis, "best_move"),
			Ponder:      getString(analysis, "ponder"),
			Evaluations: getEvaluations(analysis),
		}

		// Store in cache
		s.setCache(context.Background(), req.FEN, depth, multipv, resp)

		resultChan <- result{resp, nil}
	}()

	select {
	case <-analysisCtx.Done():
		writeJSON(w, http.StatusGatewayTimeout, AnalyzeResponse{Error: "Analysis timeout"})
	case r := <-resultChan:
		if r.err != nil {
			writeJSON(w, http.StatusInternalServerError, AnalyzeResponse{Error: r.err.Error()})
		} else {
			writeJSON(w, http.StatusOK, r.resp)
		}
	}
}

func (s *Server) evaluateHandler(w http.ResponseWriter, r *http.Request) {
	// Same as analyze but returns only the evaluation for the current position
	s.analyzeHandler(w, r)
}

func (s *Server) wsHandler(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}
	defer conn.Close()

	engine := s.pool.Get()
	defer s.pool.Put(engine)

	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			break
		}

		var req AnalyzeRequest
		if err := json.Unmarshal(msg, &req); err != nil {
			conn.WriteJSON(map[string]string{"error": "Invalid JSON"})
			continue
		}

		if req.FEN == "" {
			conn.WriteJSON(map[string]string{"error": "FEN is required"})
			continue
		}

		depth := req.Depth
		if depth <= 0 {
			depth = defaultDepth
		}
		movetime := req.Time
		if movetime <= 0 {
			movetime = defaultTime
		}
		multipv := req.MultiPV
		if multipv <= 0 {
			multipv = defaultMultiPV
		}

		// Check cache
		ctx := context.Background()
		if cached, err := s.getCache(ctx, req.FEN, depth, multipv); err == nil {
			conn.WriteJSON(cached)
			continue
		}

		analysis, err := engine.AnalyzePosition(req.FEN, depth, movetime, multipv)
		if err != nil {
			conn.WriteJSON(map[string]string{"error": err.Error()})
			continue
		}

		resp := AnalyzeResponse{
			FEN:         req.FEN,
			BestMove:    getString(analysis, "best_move"),
			Ponder:      getString(analysis, "ponder"),
			Evaluations: getEvaluations(analysis),
		}

		// Store in cache
		s.setCache(ctx, req.FEN, depth, multipv, &resp)

		conn.WriteJSON(resp)
	}
}

func (s *Server) Close() {
	s.pool.Close()
	s.redisClient.Close()
}

func (s *Server) Router() http.Handler {
	return s.router
}

// Helper functions
func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func getEvaluations(m map[string]interface{}) []map[string]interface{} {
	if v, ok := m["evaluations"].([]map[string]interface{}); ok {
		return v
	}
	return nil
}

func isValidFEN(fen string) bool {
	// Basic FEN validation
	parts := strings.Split(fen, " ")
	if len(parts) != 6 {
		return false
	}
	// Check board part
	board := parts[0]
	ranks := strings.Split(board, "/")
	if len(ranks) != 8 {
		return false
	}
	for _, rank := range ranks {
		count := 0
		for _, c := range rank {
			if c >= '1' && c <= '8' {
				count += int(c - '0')
			} else if strings.ContainsRune("pnbrqkPNBRQK", c) {
				count++
			} else {
				return false
			}
		}
		if count != 8 {
			return false
		}
	}
	return true
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Println("Starting Stockfish REST API server...")

	// Get pool size from env or default to 2
	poolSize := 2
	if envSize := os.Getenv("STOCKFISH_POOL_SIZE"); envSize != "" {
		if n, err := strconv.Atoi(envSize); err == nil && n > 0 {
			poolSize = n
		}
	}

	port := "57015"
	if envPort := os.Getenv("PORT"); envPort != "" {
		port = envPort
	}

	server, err := NewServer(poolSize)
	if err != nil {
		log.Fatalf("Failed to create server: %v", err)
	}
	defer server.Close()

	// Add CORS middleware
	handler := corsMiddleware(server.Router())

	log.Printf("Server listening on port %s with %d engine(s)", port, poolSize)
	log.Fatal(http.ListenAndServe(":"+port, handler))
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}