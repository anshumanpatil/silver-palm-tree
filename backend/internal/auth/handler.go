package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

const cookieName = "jyotish_session"
const sessionLifetime = 7 * 24 * time.Hour

type Handler struct {
	store     Store
	logger    *slog.Logger
	secure    bool
	dummyHash []byte
}

func NewHandler(store Store, logger *slog.Logger, secure bool) (*Handler, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &Handler{store: store, logger: logger, secure: secure, dummyHash: hash}, nil
}

func (h *Handler) RegisterRoutes(router gin.IRoutes) {
	router.POST("/api/auth/register", h.sameOrigin, h.register)
	router.POST("/api/auth/login", h.sameOrigin, h.login)
	router.POST("/api/auth/logout", h.sameOrigin, h.logout)
	router.GET("/api/auth/me", h.me)
}

func (h *Handler) sameOrigin(c *gin.Context) {
	if origin := c.GetHeader("Origin"); origin != "" {
		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !strings.EqualFold(parsed.Host, c.Request.Host) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Origin not allowed"})
			return
		}
	}
	c.Next()
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func parseCredentials(c *gin.Context) (credentials, bool) {
	var input credentials
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return input, false
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	address, err := mail.ParseAddress(input.Email)
	if err != nil || address.Address != input.Email || len(input.Email) > 254 || len(input.Password) < 8 || len(input.Password) > 72 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid email and a password between 8 and 72 bytes"})
		return input, false
	}
	return input, true
}

func (h *Handler) register(c *gin.Context) {
	input, ok := parseCredentials(c)
	if !ok {
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		h.internalError(c, err)
		return
	}
	user, err := h.store.CreateUser(c.Request.Context(), input.Email, string(hash))
	if errors.Is(err, ErrDuplicateEmail) {
		c.JSON(http.StatusConflict, gin.H{"error": "Email already registered"})
		return
	}
	if err != nil {
		h.internalError(c, err)
		return
	}
	h.startSession(c, user, http.StatusCreated)
}

func (h *Handler) login(c *gin.Context) {
	input, ok := parseCredentials(c)
	if !ok {
		return
	}
	user, err := h.store.FindUser(c.Request.Context(), input.Email)
	if err != nil && !errors.Is(err, ErrNotFound) {
		h.internalError(c, err)
		return
	}
	hash := h.dummyHash
	if err == nil {
		hash = []byte(user.Password)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(input.Password)) != nil || errors.Is(err, ErrNotFound) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid email or password"})
		return
	}
	h.startSession(c, user, http.StatusOK)
}

func (h *Handler) startSession(c *gin.Context, user User, status int) {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		h.internalError(c, err)
		return
	}
	hash := sha256.Sum256(token)
	expiry := time.Now().Add(sessionLifetime)
	if err := h.store.CreateSession(c.Request.Context(), user.ID, hash[:], expiry); err != nil {
		h.internalError(c, err)
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: cookieName, Value: base64.RawURLEncoding.EncodeToString(token), Path: "/", HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteStrictMode, Expires: expiry, MaxAge: int(sessionLifetime.Seconds())})
	c.Header("Cache-Control", "no-store")
	c.JSON(status, gin.H{"user": user})
}

func tokenHash(c *gin.Context) []byte {
	value, err := c.Cookie(cookieName)
	if err != nil {
		return nil
	}
	token, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(token) != 32 {
		return nil
	}
	hash := sha256.Sum256(token)
	return hash[:]
}

func (h *Handler) me(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	hash := tokenHash(c)
	if hash == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Not authenticated"})
		return
	}
	user, err := h.store.FindSession(c.Request.Context(), hash, time.Now())
	if errors.Is(err, ErrNotFound) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Not authenticated"})
		return
	}
	if err != nil {
		h.internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}

func (h *Handler) logout(c *gin.Context) {
	if hash := tokenHash(c); hash != nil {
		if err := h.store.DeleteSession(c.Request.Context(), hash); err != nil {
			h.internalError(c, err)
			return
		}
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: cookieName, Path: "/", HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusNoContent)
}

func (h *Handler) internalError(c *gin.Context, err error) {
	h.logger.Error("authentication error", "error", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "An internal error occurred"})
}
