package controllers

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"blog-api/config"
	"blog-api/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var nonAlphanumericRegex = regexp.MustCompile(`[^a-z0-9]+`)

type CreatePostRequest struct {
	Title      string `json:"title" binding:"required,min=3,max=200"`
	Slug       string `json:"slug" binding:"omitempty,max=220"`
	Content    string `json:"content" binding:"required"`
	CategoryID *uint  `json:"category_id"`
	Status     string `json:"status"`
}

type UpdatePostRequest struct {
	Title      *string `json:"title"`
	Slug       *string `json:"slug"`
	Content    *string `json:"content"`
	CategoryID *uint   `json:"category_id"`
	Status     *string `json:"status"`
}

func slugify(input string) string {
	lower := strings.ToLower(strings.TrimSpace(input))
	slug := nonAlphanumericRegex.ReplaceAllString(lower, "-")
	slug = strings.Trim(slug, "-")
	if len(slug) > 200 {
		slug = strings.Trim(slug[:200], "-")
	}
	return slug
}

func generateUniqueSlug(baseTitle string, excludeID uint) (string, error) {
	base := slugify(baseTitle)
	if base == "" {
		base = fmt.Sprintf("post-%d", time.Now().UnixNano())
	}

	candidate := base
	for suffix := 2; suffix < 10000; suffix++ {
		var count int64
		query := config.DB.Model(&models.Post{}).Where("slug = ?", candidate)
		if excludeID > 0 {
			query = query.Where("id != ?", excludeID)
		}
		if err := query.Count(&count).Error; err != nil {
			return "", err
		}
		if count == 0 {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s-%d", base, suffix)
	}

	return fmt.Sprintf("%s-%d", base, time.Now().UnixNano()), nil
}

func normalizePostStatus(raw string) (string, bool) {
	status := strings.ToLower(strings.TrimSpace(raw))
	if status == "" {
		return models.PostStatusDraft, true
	}
	if status == models.PostStatusDraft || status == models.PostStatusPublished {
		return status, true
	}
	return "", false
}

func verifyCategoryExists(categoryID uint) (bool, error) {
	var category models.Category
	err := config.DB.First(&category, categoryID).Error
	if err == nil {
		return true, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return false, err
}

func CreatePost(c *gin.Context) {
	var req CreatePostRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid post input",
			"errors":  err.Error(),
		})
		return
	}

	title := strings.TrimSpace(req.Title)
	content := strings.TrimSpace(req.Content)
	if len(title) < 3 || len(title) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Title must be between 3 and 200 characters",
		})
		return
	}
	if content == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Content cannot be empty",
		})
		return
	}

	status, ok := normalizePostStatus(req.Status)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Status must be either 'draft' or 'published'",
		})
		return
	}

	if req.CategoryID != nil {
		if *req.CategoryID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Invalid category_id",
			})
			return
		}
		exists, err := verifyCategoryExists(*req.CategoryID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Failed to verify category",
			})
			return
		}
		if !exists {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Category not found",
			})
			return
		}
	}

	var finalSlug string
	if strings.TrimSpace(req.Slug) != "" {
		finalSlug = slugify(req.Slug)
		if finalSlug == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Invalid slug format",
			})
			return
		}
		var existing models.Post
		err := config.DB.Where("slug = ?", finalSlug).First(&existing).Error
		if err == nil {
			c.JSON(http.StatusConflict, gin.H{
				"success": false,
				"message": "Post slug already exists",
			})
			return
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Failed to verify slug uniqueness",
			})
			return
		}
	} else {
		var err error
		finalSlug, err = generateUniqueSlug(title, 0)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Failed to generate post slug",
			})
			return
		}
	}

	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	post := models.Post{
		UserID:     userID,
		CategoryID: req.CategoryID,
		Title:      title,
		Slug:       finalSlug,
		Content:    content,
		Status:     status,
	}

	if err := config.DB.Create(&post).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Failed to create post",
		})
		return
	}

	config.DB.Preload("User").Preload("Category").First(&post, post.ID)

	c.JSON(http.StatusCreated, gin.H{
		"success": true,
		"message": "Post created successfully",
		"data":    post,
	})
}

func GetPosts(c *gin.Context) {
	page := 1
	if rawPage := strings.TrimSpace(c.Query("page")); rawPage != "" {
		parsed, err := strconv.Atoi(rawPage)
		if err != nil || parsed < 1 {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Query parameter 'page' must be a positive integer",
			})
			return
		}
		page = parsed
	}

	limit := 10
	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Query parameter 'limit' must be a positive integer",
			})
			return
		}
		if parsed > 100 {
			parsed = 100
		}
		limit = parsed
	}

	query := config.DB.Model(&models.Post{})

	if search := strings.TrimSpace(c.Query("search")); search != "" {
		query = query.Where("LOWER(title) LIKE ?", "%"+strings.ToLower(search)+"%")
	}

	if rawCategoryID := strings.TrimSpace(c.Query("category_id")); rawCategoryID != "" {
		categoryID, err := strconv.ParseUint(rawCategoryID, 10, 64)
		if err != nil || categoryID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Query parameter 'category_id' must be a positive integer",
			})
			return
		}
		query = query.Where("category_id = ?", uint(categoryID))
	}

	statusFilter := strings.ToLower(strings.TrimSpace(c.Query("status")))
	if statusFilter != "" && statusFilter != models.PostStatusDraft && statusFilter != models.PostStatusPublished {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Query parameter 'status' must be 'draft' or 'published'",
		})
		return
	}

	userIDVal, isAuthenticated := c.Get("user_id")
	roleVal, _ := c.Get("user_role")
	userID, _ := userIDVal.(uint)
	userRole, _ := roleVal.(string)

	if !isAuthenticated {
		if statusFilter == models.PostStatusDraft {
			c.JSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "Guest users are not allowed to access draft posts",
			})
			return
		}
		query = query.Where("status = ?", models.PostStatusPublished)
	} else if userRole == models.RoleAdmin {
		if statusFilter != "" {
			query = query.Where("status = ?", statusFilter)
		}
	} else {
		switch statusFilter {
		case models.PostStatusPublished:
			query = query.Where("status = ?", models.PostStatusPublished)
		case models.PostStatusDraft:
			query = query.Where("status = ? AND user_id = ?", models.PostStatusDraft, userID)
		default:
			query = query.Where("status = ? OR user_id = ?", models.PostStatusPublished, userID)
		}
	}

	var totalItems int64
	if err := query.Count(&totalItems).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Failed to count posts",
		})
		return
	}

	offset := (page - 1) * limit
	posts := make([]models.Post, 0)
	if err := query.
		Preload("User").
		Preload("Category").
		Order("created_at DESC, id DESC").
		Limit(limit).
		Offset(offset).
		Find(&posts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Failed to retrieve posts",
		})
		return
	}

	totalPages := 0
	if totalItems > 0 {
		totalPages = int(math.Ceil(float64(totalItems) / float64(limit)))
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Posts retrieved successfully",
		"data":    posts,
		"meta": gin.H{
			"page":        page,
			"limit":       limit,
			"total_items": totalItems,
			"total_pages": totalPages,
		},
	})
}

func GetPostDetail(c *gin.Context) {
	identifier := strings.TrimSpace(c.Param("id"))
	if identifier == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Post ID or slug is required",
		})
		return
	}

	var post models.Post
	var err error
	if numericID, parseErr := strconv.ParseUint(identifier, 10, 64); parseErr == nil && numericID > 0 {
		err = config.DB.Preload("User").Preload("Category").First(&post, uint(numericID)).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = config.DB.Preload("User").Preload("Category").Where("slug = ?", identifier).First(&post).Error
		}
	} else {
		err = config.DB.Preload("User").Preload("Category").Where("slug = ?", identifier).First(&post).Error
	}

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"success": false,
				"message": "Post not found",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Failed to retrieve post",
		})
		return
	}

	if post.Status == models.PostStatusDraft {
		userIDVal, isAuthenticated := c.Get("user_id")
		roleVal, _ := c.Get("user_role")
		userID, _ := userIDVal.(uint)
		userRole, _ := roleVal.(string)

		if !isAuthenticated {
			c.JSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "Draft posts cannot be accessed by guest users",
			})
			return
		}
		if userRole != models.RoleAdmin && post.UserID != userID {
			c.JSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": "You do not have permission to access this draft post",
			})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Post retrieved successfully",
		"data":    post,
	})
}

func UpdatePost(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid post ID",
		})
		return
	}

	var post models.Post
	if err := config.DB.First(&post, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"success": false,
				"message": "Post not found",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Failed to retrieve post",
		})
		return
	}

	userIDVal, _ := c.Get("user_id")
	roleVal, _ := c.Get("user_role")
	userID, _ := userIDVal.(uint)
	userRole, _ := roleVal.(string)

	if userRole != models.RoleAdmin && post.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{
			"success": false,
			"message": "You are not authorized to update this post",
		})
		return
	}

	var req UpdatePostRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid post update input",
			"errors":  err.Error(),
		})
		return
	}

	if req.Title == nil && req.Slug == nil && req.Content == nil && req.CategoryID == nil && req.Status == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "At least one field must be provided for update",
		})
		return
	}

	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if len(title) < 3 || len(title) > 200 {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Title must be between 3 and 200 characters",
			})
			return
		}
		post.Title = title
	}

	if req.Content != nil {
		content := strings.TrimSpace(*req.Content)
		if content == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Content cannot be empty",
			})
			return
		}
		post.Content = content
	}

	if req.Status != nil {
		if strings.TrimSpace(*req.Status) == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Status cannot be empty",
			})
			return
		}
		status, ok := normalizePostStatus(*req.Status)
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Status must be either 'draft' or 'published'",
			})
			return
		}
		post.Status = status
	}

	if req.CategoryID != nil {
		if *req.CategoryID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Invalid category_id",
			})
			return
		}
		exists, verifyErr := verifyCategoryExists(*req.CategoryID)
		if verifyErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Failed to verify category",
			})
			return
		}
		if !exists {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Category not found",
			})
			return
		}
		post.CategoryID = req.CategoryID
	}

	if req.Slug != nil {
		newSlug := slugify(*req.Slug)
		if newSlug == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": "Invalid slug format",
			})
			return
		}
		var conflict models.Post
		err := config.DB.Where("slug = ? AND id != ?", newSlug, post.ID).First(&conflict).Error
		if err == nil {
			c.JSON(http.StatusConflict, gin.H{
				"success": false,
				"message": "Post slug already exists",
			})
			return
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Failed to verify slug uniqueness",
			})
			return
		}
		post.Slug = newSlug
	}

	if err := config.DB.Save(&post).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Failed to update post",
		})
		return
	}

	config.DB.Preload("User").Preload("Category").First(&post, post.ID)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Post updated successfully",
		"data":    post,
	})
}

func DeletePost(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid post ID",
		})
		return
	}

	var post models.Post
	if err := config.DB.First(&post, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"success": false,
				"message": "Post not found",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Failed to retrieve post",
		})
		return
	}

	userIDVal, _ := c.Get("user_id")
	roleVal, _ := c.Get("user_role")
	userID, _ := userIDVal.(uint)
	userRole, _ := roleVal.(string)

	if userRole != models.RoleAdmin && post.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{
			"success": false,
			"message": "You are not authorized to delete this post",
		})
		return
	}

	if err := config.DB.Delete(&post).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Failed to delete post",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Post deleted successfully",
	})
}
