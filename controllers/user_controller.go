package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func GetProfile(c *gin.Context) {
	currentuser, check := c.Get("current_user")

	if !check {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": "Unauthorized",
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "User Profile",
		"data":    currentuser,
	})
}
