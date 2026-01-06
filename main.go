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

	"github.com/CoupDeGrace92/chirpy/internal/auth"
	"github.com/CoupDeGrace92/chirpy/internal/database"
	"github.com/google/uuid"
	"github.com/joho/godotenv"

	_ "github.com/lib/pq"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	db             *database.Queries
	secret         string
}

type User struct {
	ID           uuid.UUID `json:"id"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Email        string    `json:"email"`
	Token        string    `json:"token"`
	RefreshToken string    `json:"refresh_token"`
}
type Chirp struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Body      string    `json:"body"`
	UserID    uuid.UUID `json:"user_id"`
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
		Email    string `json:"email"`
		Password string `json:"password"`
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
	if params.Password == "" {
		log.Printf("No password given")
		w.WriteHeader(http.StatusNotAcceptable)
		return
	}
	passHash, err := auth.HashPassword(params.Password)
	if err != nil {
		log.Printf("Error hashing password string: %s", err)
		w.WriteHeader(500)
		return
	}

	createParams := database.CreateUserParams{
		Email:          params.Email,
		HashedPassword: passHash,
	}
	user, err := cfg.db.CreateUser(r.Context(), createParams)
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
		Body string `json:"body"`
	}

	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		log.Printf("Error retrieving token %v", err)
		w.WriteHeader(500)
		return
	}

	userID, err := auth.ValidateJWT(token, cfg.secret)
	if err != nil {
		log.Printf("Error validating token: %v", err)
		w.WriteHeader(401)
		return
	}

	decoder := json.NewDecoder(r.Body)
	var params parameters
	var resp Chirp

	err = decoder.Decode(&params)
	if err != nil {
		log.Printf("Error decoding params %v", err)
		w.WriteHeader(500)
		return
	} else if len(params.Body) > 140 {
		log.Printf("Chirp is too long")
		w.WriteHeader(400)
	} else {
		resp.Body = profanityFilter(params.Body)
		resp.UserID = userID
		chirpParams := database.CreateChirpParams{
			Body:   resp.Body,
			UserID: userID,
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

func (cfg *apiConfig) handlerLogin(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Password string `json:"password"`
		Email    string `json:"email"`
		Expires  int    `json:"expires_in_seconds"`
	}
	var params parameters
	params.Expires = 3600
	decoder := json.NewDecoder(r.Body)
	err := decoder.Decode(&params)
	if err != nil {
		log.Printf("Error decoding response body: %s", err)
		w.WriteHeader(500)
		return
	}
	if params.Expires > 3600 {
		params.Expires = 3600
	}
	userWithHash, err := cfg.db.GetPassHash(r.Context(), params.Email)
	if err != nil {
		log.Printf("Error fetching hash: %s", err)
		w.WriteHeader(500)
		return
	}
	authenticated, err := auth.CheckPasswordHash(params.Password, userWithHash.HashedPassword)
	if err != nil {
		log.Printf("Error authenticating password: %s", err)
		w.WriteHeader(500)
		return
	}
	if !authenticated {
		log.Printf("Unauthorized login attempt on %s", params.Email)
		w.WriteHeader(401)
		return
	}

	token, err := auth.MakeJWT(userWithHash.ID, cfg.secret, time.Duration(params.Expires)*time.Second)
	if err != nil {
		log.Printf("Error creating JSON web token: %v", err)
		w.WriteHeader(500)
		return
	}

	refresh, err := auth.MakeRefreshToken()
	if err != nil {
		log.Printf("Error creating a refresh token: %v", err)
	}

	user := User{
		ID:           userWithHash.ID,
		CreatedAt:    userWithHash.CreatedAt,
		UpdatedAt:    userWithHash.UpdatedAt,
		Email:        userWithHash.Email,
		Token:        token,
		RefreshToken: refresh,
	}
	//NOW WE WANT TO ADD THE REFRESH TOKEN AND THE TIME TO THE DATABASE
	RefreshParams := database.CreateRefreshTokenParams{
		Token:     refresh,
		UserID:    userWithHash.ID,
		ExpiresAt: time.Now().AddDate(0, 0, 60),
	}

	err = cfg.db.CreateRefreshToken(r.Context(), RefreshParams)
	if err != nil {
		log.Printf("Error creating refresh token: %v", err)
	}

	w.WriteHeader(200)
	w.Header().Set("Content-Type", "application/json")
	err = json.NewEncoder(w).Encode(user)
	if err != nil {
		log.Printf("Error encoding user struct back to user: %s", err)
	}
}

func (cfg *apiConfig) handlerCleanRefresh(w http.ResponseWriter, r *http.Request) {
	//This endpoint also needs to be changed to be admin only
	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		log.Printf("Error retrieving token %v", err)
		w.WriteHeader(500)
		return
	}

	_, err = auth.ValidateJWT(token, cfg.secret)
	if err != nil {
		log.Printf("Error validating token: %v", err)
		w.WriteHeader(401)
		return
	}

	type Deleted struct {
		NumDeleted int `json:"deleted"`
	}

	rawDeleted, err := cfg.db.CleanupRefreshTokens(r.Context())
	if err != nil {
		log.Printf("Error cleaning refresh token database: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	deleted := Deleted{
		NumDeleted: int(rawDeleted),
	}

	w.WriteHeader(http.StatusOK)
	w.Header().Set("Content-Type", "application/json")
	err = json.NewEncoder(w).Encode(deleted)
	if err != nil {
		log.Printf("Error encoding number deleted entries back to user: %v", err)
	}
}

func (cfg *apiConfig) handlerGetTokenFromRefresh(w http.ResponseWriter, r *http.Request) {
	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		log.Printf("Error getting refresh token: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	userID, err := cfg.db.GetUserFromRefresh(r.Context(), token)
	if err != nil {
		log.Printf("Error retrieving user from db: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	outToken, err := auth.MakeJWT(userID, cfg.secret, time.Hour)
	if err != nil {
		log.Printf("Error creating auth token: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	type Resp struct {
		Token string `json:"new_token"`
	}

	resp := Resp{
		Token: outToken,
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(resp)
	if err != nil {
		log.Printf("Error encoding new token back to user: %v", err)
	}
}

func main() {
	godotenv.Load()
	dbURL := os.Getenv("DB_URL")
	secKey := os.Getenv("SIGNING_KEY")

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Printf("Unexpected error opening database: %s", err)
		return
	}
	dbQueries := database.New(db)

	var apiCfg apiConfig
	apiCfg.db = dbQueries
	apiCfg.secret = secKey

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
	ServerMux.Handle("POST /api/login", apiCfg.middlewareMetricsInc(http.HandlerFunc(apiCfg.handlerLogin)))
	ServerMux.Handle("POST /admin/cleanup_refresh_tokens", http.HandlerFunc(apiCfg.handlerCleanRefresh))
	ServerMux.Handle("POST /api/refresh", apiCfg.middlewareMetricsInc(http.HandlerFunc(apiCfg.handlerGetTokenFromRefresh)))

	server := &http.Server{
		Handler: ServerMux,
		Addr:    ":8080",
	}

	err = server.ListenAndServe()
	if err != nil {
		fmt.Printf("Server failed: %v\n", err)
	}
}
