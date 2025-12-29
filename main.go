package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/CoupDeGrace92/chirpy/internal/database"
	"github.com/google/uuid"
	"github.com/joho/godotenv"

	_ "github.com/lib/pq"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	db             *database.Queries
}

type User struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Email     string    `json:"email"`
}
type Chirp struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Body      string    `json:"body"`
	UserID    uuid.UUID `json:"UserID"`
}

func profanityFilter(s string) string {
	profane := map[string]struct{}{
		"kerfuffle": struct{}{},
		"sharbert":  struct{}{},
		"fornax":    struct{}{},
	}
	strSlice := strings.Split(s, " ")
	for i, word := range strSlice {
		_, ok := profane[strings.ToLower(word)]
		if ok {
			strSlice[i] = "****"
		}
	}
	return strings.Join(strSlice, " ")

}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

/*func (cfg *apiConfig) middlewareMetricsInc(next api.Handler) api.Handler{
	cfg.fileserverHits.Add(1)
	return next
}*/

func readinessHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(http.StatusText(http.StatusOK)))
}

func (cfg *apiConfig) handlerMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	value := cfg.fileserverHits.Load()
	out := fmt.Sprintf(`
	<html>
  		<body>
    		<h1>Welcome, Chirpy Admin</h1>
    		<p>Chirpy has been visited %d times!</p>
  		</body>
	</html>`, value)
	w.Write([]byte(out))
}

func (cfg *apiConfig) handlerReset(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")

	if os.Getenv("PLATFORM") != "dev" {
		w.WriteHeader(403)
		log.Printf("Unauthorized user attempted to reset users")
		return
	}

	w.WriteHeader(http.StatusOK)
	cfg.fileserverHits.Store(0)
	w.Write([]byte("Hits reset to 0\n"))
	err := cfg.db.TruncateUsers(r.Context())
	if err != nil {
		log.Printf("Error resetting database: %s", err)
	}
}

func (cfg *apiConfig) handlerCreateUser(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Email string `json:"email"`
	}

	decoder := json.NewDecoder(r.Body)
	var params parameters
	var resp User
	err := decoder.Decode(&params)
	if err != nil {
		log.Printf("Error decoding paramaters: %s\n", err)
		w.WriteHeader(500)
		return
	}
	//We now have the request parameters in the resp struct.
	user, err := cfg.db.CreateUser(r.Context(), params.Email)
	if err != nil {
		log.Printf("Error creating user: %s\n", err)
		w.WriteHeader(500)
		return
	}
	resp.ID = user.ID
	resp.CreatedAt = user.CreatedAt
	resp.UpdatedAt = user.UpdatedAt
	resp.Email = user.Email

	dat, err := json.Marshal(resp)
	if err != nil {
		log.Printf("Error Marshalling Response: %s\n", err)
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(201)
	w.Header().Set("Content-Type", "application/json")
	w.Write(dat)
}

func (cfg *apiConfig) handlerChirp(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Body   string    `json:"body"`
		UserID uuid.UUID `json:"user_id"`
	}

	decoder := json.NewDecoder(r.Body)
	var params parameters
	var resp Chirp

	err := decoder.Decode(&params)
	if err != nil {
		log.Printf("Error decoding params %v", err)
		w.WriteHeader(500)
		return
	} else if len(params.Body) > 140 {
		log.Printf("Chirp is too long")
		w.WriteHeader(400)
	} else {
		resp.Body = profanityFilter(params.Body)
		resp.UserID = params.UserID
		chirpParams := database.CreateChirpParams{
			Body:   resp.Body,
			UserID: resp.UserID,
		}
		chirp, err := cfg.db.CreateChirp(r.Context(), chirpParams)
		if err != nil {
			w.WriteHeader(500)
			log.Printf("Problem creating chirp: %s", err)
			return
		}
		resp.CreatedAt = chirp.CreatedAt
		resp.UpdatedAt = chirp.UpdatedAt
		resp.ID = chirp.ID
	}
	dat, err := json.Marshal(resp)
	if err != nil {
		w.WriteHeader(500)
		log.Printf("Error Marshalling response JSON: %s", err)
		return
	}
	w.WriteHeader(201)
	w.Header().Set("Content-Type", "application/json")
	w.Write(dat)
}

func (cfg *apiConfig) handlerGetChirps(w http.ResponseWriter, r *http.Request) {
	chirps, err := cfg.db.GetAllChirps(r.Context())
	if err != nil {
		w.WriteHeader(500)
		log.Printf("Error getting all chirps: %s", err)
		return
	}
	var resp []Chirp
	for _, chirp := range chirps {
		resp = append(resp, Chirp{
			ID:        chirp.ID,
			CreatedAt: chirp.CreatedAt,
			UpdatedAt: chirp.UpdatedAt,
			Body:      chirp.Body,
			UserID:    chirp.UserID,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(resp)
	// Similar to if we had marshalled
	// dat, err := marshall() ...
	if err != nil {
		log.Printf("Error encoding chirps json: %s", err)
		return
	}
}

func (cfg *apiConfig) handlerGetChirp(w http.ResponseWriter, r *http.Request) {
	chirpID := r.PathValue("chirpID")
	uuidString, err := uuid.Parse(chirpID)
	if err != nil {
		w.WriteHeader(500)
		log.Printf("Issue parsing given chrip id: %s", err)
		return
	}
	chirp, err := cfg.db.GetChirp(r.Context(), uuidString)
	if err != nil {
		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(500)
		log.Printf("Error getting chirp: %s", err)
		return
	}
	resp := Chirp{
		ID:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserID:    chirp.UserID,
	}
	w.WriteHeader(http.StatusOK)
	w.Header().Set("Content-Type", "application/json")
	err = json.NewEncoder(w).Encode(resp)
	if err != nil {
		log.Printf("Error encoding chirp json: %s", err)
		return
	}
}

func main() {
	godotenv.Load()
	dbURL := os.Getenv("DB_URL")

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Printf("Unexpected error opening database: %s", err)
		return
	}
	dbQueries := database.New(db)

	var apiCfg apiConfig
	apiCfg.db = dbQueries

	ServerMux := http.NewServeMux()
	fileserverPath := http.Dir(".")
	fileserver := http.FileServer(fileserverPath)

	ServerMux.Handle("/app/", apiCfg.middlewareMetricsInc(http.StripPrefix("/app", fileserver)))
	ServerMux.Handle("GET /api/healthz", apiCfg.middlewareMetricsInc(http.HandlerFunc(readinessHandler)))
	ServerMux.HandleFunc("GET /admin/metrics", apiCfg.handlerMetrics)
	ServerMux.HandleFunc("POST /admin/reset", apiCfg.handlerReset)
	ServerMux.Handle("POST /api/users", apiCfg.middlewareMetricsInc(http.HandlerFunc(apiCfg.handlerCreateUser)))
	ServerMux.Handle("POST /api/chirps", apiCfg.middlewareMetricsInc(http.HandlerFunc(apiCfg.handlerChirp)))
	ServerMux.Handle("GET /api/chirps", apiCfg.middlewareMetricsInc(http.HandlerFunc(apiCfg.handlerGetChirps)))
	ServerMux.Handle("GET /api/chirps/{chirpID}", apiCfg.middlewareMetricsInc(http.HandlerFunc(apiCfg.handlerGetChirp)))

	server := &http.Server{
		Handler: ServerMux,
		Addr:    ":8080",
	}

	err = server.ListenAndServe()
	if err != nil {
		fmt.Printf("Server failed: %v\n", err)
	}
}
