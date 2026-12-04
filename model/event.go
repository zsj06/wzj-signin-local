package model

type SigninEvent struct {
	Ts         int64  `json:"ts"`
	OpenId     string `json:"openId"`
	CourseID   int    `json:"courseId"`
	SignID     int    `json:"signId"`
	CourseName string `json:"courseName"`
	IsGPS      bool   `json:"isGps"`
	Message    string `json:"message,omitempty"`
}
