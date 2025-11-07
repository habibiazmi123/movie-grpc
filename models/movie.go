package models

import "time"

type Movie struct {
	ID        string `gorm:"primaryKey"`
	Title     string
	Genre     string
	CreatedAt time.Time `gorm:"autoCreateTime:false"`
	UpdatedAt time.Time `gorm:"autoCreateTime:false"`
}
