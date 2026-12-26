package middleware

import (
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/auth0/go-jwt-middleware/v3/jwks"
	"github.com/auth0/go-jwt-middleware/v3/validator"
	"github.com/gin-gonic/gin"
)

func NewAuth0Middleware(domain, audience string) (gin.HandlerFunc, error) {
	if domain == "" || audience == "" {
		return nil, fmt.Errorf("AUTH0_DOMAIN and AUTH0_AUDIENCE are required")
	}

	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimPrefix(domain, "http://")

	issuerURL, err := url.Parse("https://" + strings.TrimRight(domain, "/") + "/")
	if err != nil {
		return nil, fmt.Errorf("invalid Auth0 domain: %w", err)
	}

	provider, err := jwks.NewCachingProvider(
		jwks.WithIssuerURL(issuerURL),
		jwks.WithCacheTTL(5*time.Minute),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create JWKS provider: %w", err)
	}

	jwtValidator, err := validator.New(
		validator.WithKeyFunc(provider.KeyFunc),
		validator.WithAlgorithm(validator.RS256),
		validator.WithIssuer(issuerURL.String()),
		validator.WithAudience(audience),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create JWT validator: %w", err)
	}

	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		parts := strings.SplitN(authHeader, " ", 2)

		tokenString := strings.TrimSpace(parts[1])

		log.Printf(
			"[Auth0 JWT] Token segments: %d",
			len(strings.Split(tokenString, ".")),
		)
		if len(parts) != 2 ||
			!strings.EqualFold(parts[0], "Bearer") ||
			strings.TrimSpace(parts[1]) == "" {
			c.AbortWithStatusJSON(401, gin.H{
				"error": "Missing or invalid authorization header",
			})
			return
		}

		if len(parts) != 2 ||
			!strings.EqualFold(parts[0], "Bearer") {
			c.AbortWithStatusJSON(401, gin.H{
				"error": "Missing or invalid authorization header",
			})
			return
		}

		log.Printf(
			"[Auth0 JWT] Token segments: %d",
			len(strings.Split(tokenString, ".")),
		)

		token, err := jwtValidator.ValidateToken(
			c.Request.Context(),
			strings.TrimSpace(parts[1]),
		)

		if err != nil {
			log.Printf("[Auth0 JWT] Validation failed: %v", err)

			c.AbortWithStatusJSON(401, gin.H{
				"error": "Invalid or expired token",
			})
			return
		}

		claims, ok := token.(*validator.ValidatedClaims)
		if !ok {
			c.AbortWithStatusJSON(401, gin.H{
				"error": "Invalid token claims",
			})
			return
		}

		c.Set("auth0_claims", claims)
		c.Set("auth0_sub", claims.RegisteredClaims.Subject)

		c.Next()
	}, nil
}
