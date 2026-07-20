package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// PublicData returns data from an unprotected route
func PublicData(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"message": "This is public data, not rate limited.",
	})
}

// ProtectedData returns data from a protected route
func ProtectedData(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"message": "This is protected data. You have successfully passed the rate limiter.",
		"data":    []int{1, 2, 3, 4, 5},
	})
}

// ProtectedUpload handles a dummy file upload route
func ProtectedUpload(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"message": "Upload successful (dummy).",
	})
}

// Metrics shows dummy metrics (stretch goal)
func Metrics(c *gin.Context) {
	// In a real application, you'd pull these from Prometheus or a central store.
	// For this demo, we just return a placeholder.
	c.JSON(http.StatusOK, gin.H{
		"message": "Metrics endpoint",
		"stats":   "Implementation would aggregate counts from Redis.",
	})
}
