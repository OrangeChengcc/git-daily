package app

import (
	"gitdaily/api/internal/contexts/discovery/application/listdaily"
	"time"
)

func dailySchedule(now time.Time, startDate string) (bool, time.Time) {
	now = now.In(listdaily.PublicationLocation)
	next := time.Date(now.Year(), now.Month(), now.Day(), 0, 5, 0, 0, listdaily.PublicationLocation)
	if !now.Before(next) {
		next = next.AddDate(0, 0, 1)
	}
	today := now.Format("2006-01-02")
	due := now.Hour() > 0 || (now.Hour() == 0 && now.Minute() >= 5)
	return due && today >= startDate, next
}
