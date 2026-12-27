package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"wzj_signin/config"
	"wzj_signin/db"
	"wzj_signin/mail"
	"wzj_signin/model"
	"wzj_signin/qr"

	"github.com/spf13/viper"
)

var ErrInvalidOpenID = errors.New("登录信息失效")

var getAllSignsUrl = "https://v18.teachermate.cn/wechat-api/v1/class-attendance/student/active_signs"
var signInUrl = "https://v18.teachermate.cn/wechat-api/v1/class-attendance/student-sign-in"

var httpClient = &http.Client{Timeout: 20 * time.Second}

func effectiveServerAddress() string {
	serverAddress := viper.GetString("app.url")
	if envAddress := os.Getenv("SERVER_ADDRESS"); envAddress != "" {
		serverAddress = envAddress
	}
	// 兼容通过 PORT 运行在非 8080 端口的情况（仅在未指定 SERVER_ADDRESS 时生效）
	if os.Getenv("SERVER_ADDRESS") == "" {
		if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
			serverAddress = strings.ReplaceAll(serverAddress, ":8080", ":"+port)
		}
	}
	return serverAddress
}

// Only explicit authentication failures end a registration. Avoid matching
// text in course names or gateway responses, and decode escaped JSON first.
func loginExpired(status int, body []byte) bool {
	switch status {
	case http.StatusUnauthorized:
		return true
	case http.StatusOK, http.StatusBadRequest, http.StatusForbidden, http.StatusUnprocessableEntity:
	default:
		return false
	}
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		return false
	}
	switch msg[0] {
	case '[', '<':
		return false
	case '{':
		var fields map[string]json.RawMessage
		if json.Unmarshal(body, &fields) != nil {
			return false
		}
		for _, key := range []string{"message", "msg", "error", "errMsg", "errmsg", "detail"} {
			if raw := fields[key]; len(raw) > 0 && loginExpired(status, raw) {
				return true
			}
		}
		return false
	case '"':
		if json.Unmarshal(body, &msg) != nil {
			return false
		}
	}
	for _, reason := range []string{"登录信息失效", "登录信息已失效", "登录信息过期", "登录信息已过期", "登录已过期", "登录已失效", "登录状态已过期", "登录状态已失效"} {
		if strings.Contains(msg, reason) {
			return true
		}
	}
	return false
}

// 获取每一个OpenId的全部签到
func GetAllSigns(openId string) ([]model.SignData, error) {
	req, err := http.NewRequest("GET", getAllSignsUrl, nil)
	if err != nil {
		log.Println("Error creating GetAllSigns request:", err)
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36 Edg/122.0.0.0")
	req.Header.Set("Openid", openId)
	req.Header.Set("Host", "v18.teachermate.cn")
	response, err := httpClient.Do(req)
	if err != nil {
		log.Println("Error sending GetAllSigns request:", err)
		return nil, err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("read active signs response: %w", err)
	}
	if loginExpired(response.StatusCode, body) {
		return nil, ErrInvalidOpenID
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("active signs request returned HTTP %d", response.StatusCode)
	}
	var signList []model.SignData
	if err := json.Unmarshal(body, &signList); err != nil {
		return nil, fmt.Errorf("parse active signs response: %w", err)
	}
	return signList, nil
}

// 辅助函数：从本地存储获取用户自定义经纬度
// 期望格式: "经度,纬度" 例如 "113.399319,23.038859"
// 返回: lat(纬度), lon(经度), success
func GetUserLocation(openId string) (float64, float64, bool) {
	// 读取键名为 wzj:gps:openid
	val, err := db.Get("wzj:gps:" + openId)
	if err != nil || val == "" {
		return 0, 0, false
	}

	// 此时 val 应该是 "113.399319,23.038859"
	val = strings.ReplaceAll(val, "，", ",") // 兼容中文逗号
	parts := strings.Split(val, ",")
	if len(parts) != 2 {
		return 0, 0, false
	}

	// parts[0] 是 Lon (经度)
	// parts[1] 是 Lat (纬度)
	lon, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	lat, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)

	if err1 != nil || err2 != nil {
		log.Println("Invalid GPS coordinates")
		return 0, 0, false
	}

	return lat, lon, true
}

// ActiveQRs returns a sorted snapshot for storage and unique notifications.
// The order of the upstream response can change between polls.
func ActiveQRs(signs []model.SignData) (keys []string, activities []model.SignData) {
	seen := make(map[string]bool)
	for _, sign := range signs {
		if sign.IsQR == 0 || sign.CourseID <= 0 || sign.SignID <= 0 {
			continue
		}
		key := fmt.Sprintf("%d,%d", sign.CourseID, sign.SignID)
		if !seen[key] {
			keys = append(keys, key)
			activities = append(activities, sign)
			seen[key] = true
		}
	}
	sort.Strings(keys)
	return keys, activities
}

// A QR activity requires a manual scan. Its browser reminder is already in
// the monitor snapshot, independently of email cooldown or delivery.
func NotifyQR(sign model.SignData, monitor db.Monitor) {
	if sign.IsQR == 0 || sign.CourseID <= 0 || sign.SignID <= 0 || !monitor.Active() {
		return
	}
	key := fmt.Sprintf("wzj:repeat:%s%d", monitor.OpenID, sign.SignID)
	send, err := db.SetNX(key, sign.SignID, 5*time.Minute)
	if err != nil {
		log.Println("Save QR notification cooldown:", err)
	}
	if !monitor.Active() {
		return
	}
	// A restart loses live connections but preserves the email cooldown.
	if send || qr.Status(sign.CourseID, sign.SignID) == "" {
		qr.InitQrSign(sign.CourseID, sign.SignID)
	}
	if send && config.Current().Mail.Enabled {
		page := fmt.Sprintf("%s/static/qr.html?sign=%d&course=%d", effectiveServerAddress(), sign.SignID, sign.CourseID)
		recipient := FindEmailByOpenId(monitor.OpenID)
		if recipient != "" && monitor.Active() {
			go mail.SendEmail(sign.Name+"正在二维码签到，需要手动完成",
				"请打开二维码页面，使用微信扫一扫完成签到。\n二维码页面："+page, recipient)
		}
	}
}

// 提交签到
func Signin(sign model.SignData, monitor db.Monitor) {
	if sign.IsQR != 0 {
		NotifyQR(sign, monitor)
		return
	}
	if !monitor.Active() {
		return
	}
	openId := monitor.OpenID
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	// 生成0到1000之间的随机整数
	randomNum := r.Intn(1001)

	courseId := sign.CourseID
	signId := sign.SignID
	courseName := sign.Name

	// 1. 避免重复签到
	openidSign := fmt.Sprintf("wzj:repeat:%s%d", openId, signId)
	if _, err := db.Get(openidSign); err == nil {
		log.Println(randomNum, "Repeated Sign", signId)
		return
	}

	// 1.1 避免并发/间隔过短导致重复请求：加一个短期 in-flight 锁
	// 说明：startTimer 可能在上一次 Signin 还在 delay 时又启动新的 goroutine。
	inflightKey := fmt.Sprintf("wzj:inflight:%s%d", openId, signId)
	delay := config.Current().NormalDelay
	lockSeconds := 120
	if (sign.IsGPS == 1 || sign.IsGPS == 0) && delay > 0 {
		lockSeconds += delay
	}
	locked, err := db.SetNX(inflightKey, 1, time.Duration(lockSeconds)*time.Second)
	if err != nil {
		log.Println(randomNum, "Error acquiring inflight lock:", err)
	}
	if !locked {
		log.Println(randomNum, "In-flight Sign", signId)
		return
	}
	defer func() { _ = db.Del(inflightKey) }()

	if sign.IsGPS == 1 || sign.IsGPS == 0 {
		log.Println(randomNum, "delay for", delay)
		if !monitor.Wait(time.Duration(delay) * time.Second) {
			return
		}
	}

	// 4. 再次检查重复
	if _, err := db.Get(openidSign); err == nil {
		log.Println(randomNum, "Repeated Sign x2", signId)
		return
	}

	// ================= GPS 核心逻辑：获取坐标 =================

	// 默认坐标 (来自配置文件 config.yml) - 需要你在 config.yml 的 app 下也配置 lat/lon
	lat := viper.GetFloat64("app.lat")
	lon := viper.GetFloat64("app.lon")

	// 尝试获取用户自定义坐标 (来自本地存储)
	userLat, userLon, ok := GetUserLocation(openId)
	if ok {
		lat = userLat
		lon = userLon
	}

	// 如果都没配置，防止报错，给一个默认值
	if lat == 0 || lon == 0 {
		// 采用之前硬编码的徐州默认值或你希望的任意值
		lat = 34.212723
		lon = 117.142737
	}

	// 坐标随机抖动 (防封号关键，参考了你的 checkin.go 逻辑)
	if sign.IsGPS == 1 {
		// 生成 -20 到 20 之间的随机微量
		offsetLat := float64(r.Intn(40)-20) * 0.000001
		offsetLon := float64(r.Intn(40)-20) * 0.000001
		lat += offsetLat
		lon += offsetLon
	}

	// 格式化为字符串
	latStr := strconv.FormatFloat(lat, 'f', 6, 64)
	lonStr := strconv.FormatFloat(lon, 'f', 6, 64)

	// 构造请求体：双重保险，Body里也放经纬度
	var requestBody string
	if sign.IsGPS == 1 {
		requestBody = fmt.Sprintf(`{"courseId":%d,"signId":%d,"lat":%s,"lon":%s}`, courseId, signId, latStr, lonStr)
	} else {
		// 普通签到不携带经纬度
		requestBody = fmt.Sprintf(`{"courseId":%d,"signId":%d}`, courseId, signId)
	}

	// 创建请求
	data := strings.NewReader(requestBody)
	req, err := http.NewRequest("POST", signInUrl, data)
	if err != nil {
		log.Println(randomNum, "Error creating Signin request:", err)
		return
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36 Edg/122.0.0.0")
	req.Header.Set("Openid", openId)
	req.Header.Set("Host", "v18.teachermate.cn")
	req.Header.Set("Content-Type", "application/json")

	// 双重保险：Header 里也放经纬度
	if sign.IsGPS == 1 {
		req.Header.Set("lat", latStr)
		req.Header.Set("lon", lonStr)
	}

	if !monitor.Active() {
		return
	}
	// ================= 发送请求 =================
	response, err := httpClient.Do(req)
	if err != nil {
		log.Println("Error sending Signin request:", err)
		return
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		log.Println(randomNum, "Error reading Signin response:", err)
		return
	}
	if !monitor.Active() {
		return
	}
	bodyStr := string(body)
	log.Println(randomNum, "Sign-in HTTP status:", response.StatusCode)

	// 成功判定：有时返回 JSON(studentRank)，有时返回文本(你已经签到成功)
	success := response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices &&
		(strings.Contains(bodyStr, "你已经签到成功") || strings.Contains(bodyStr, "studentRank"))

	// Record successful sign-in event for history page
	if success {
		mode := "normal"
		if sign.IsGPS == 1 {
			mode = "gps"
		}

		evt := map[string]interface{}{
			"type":       "signin",
			"mode":       mode,
			"openId":     openId,
			"courseId":   courseId,
			"signId":     signId,
			"courseName": courseName,
		}

		// If rank info exists, include it
		if strings.Contains(bodyStr, "studentRank") {
			var signResult model.SignResultData
			_ = json.Unmarshal(body, &signResult)
			evt["studentRank"] = signResult.StudentRank
			evt["signRank"] = signResult.SignRank
		}

		if b, err := json.Marshal(evt); err == nil {
			if err := monitor.AddEvent(string(b)); err != nil && !errors.Is(err, db.ErrNotFound) {
				log.Println("Save event:", err)
			}
		}
	}

	if success {
		CoolDownFor5Min(openId, signId)
	}

	if strings.Contains(string(body), "studentRank") {
		var signResult model.SignResultData
		json.Unmarshal(body, &signResult)
		mail_title := courseName + "刚刚签到！"
		mail_content := fmt.Sprintf("【签到No.%d】你是第%d个签到的！该消息仅供参考，签到结果以实际为准。[%s/C%d/S%d/%s]", signResult.SignRank, signResult.StudentRank, courseName, courseId, signId, openId)
		mail.SendEmail(mail_title, mail_content, FindEmailByOpenId(openId))
	}
}

func FindEmailByOpenId(openid string) string {
	email, err := db.Get("wzj:user:" + openid)
	if err != nil {
		log.Println("Error getting value for key:", err)
		return ""
	}
	return email
}

// 设置重复签到，五分钟冷却时间
func CoolDownFor5Min(openId string, signId int) {
	openidSign := fmt.Sprintf("wzj:repeat:%s%d", openId, signId)
	if err := db.Set(openidSign, signId, 5*time.Minute); err != nil {
		log.Println("Error setting key:", err)
		return
	}
}
