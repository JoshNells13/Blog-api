package controllers

import (
	"blog-api/config"
	"blog-api/models"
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

func GetUserById(c *gin.Context) {
	var user models.User

	id := c.Param("id")
	result := config.DB.First(&user, id)

	if result.Error != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": "Failed Get All User",
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "User Profile",
		"data":    user,
	})

}

func GetUsers(c *gin.Context) {
	var user []models.User

	result := config.DB.Find(&user)

	if result.Error != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": "Failed Get All User",
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "All Users",
		"data":    user,
	})
}
