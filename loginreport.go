package mybase

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type GovReportData struct {
	No    int    `json:"no"`           //编号
	Si    string `json:"si"`           //服务器内部用户ID
	Bt    int    `json:"bt"`           //0下线，1上线
	Ot    int64  `json:"ot"`           //时间戳，单位秒
	Ct    int    `json:"ct"`           //0已认证用户，2游客
	Di    string `json:"di,omitempty"` //设备唯一标识  ct=2传这个
	Pi    string `json:"pi,omitempty"` //用户唯一标识 ct=0传这个
	Debug bool   `json:"-"`
}

type GovReportDatas struct {
	Collections []*GovReportData `json:"collections"`
}

const maxPendingGovReports = 5000

var (
	SmAppId     = ""
	SmBizId     = ""
	SmAppSecret = ""
	SmlUrl      = ""
)
var (
	chanSig      = make(chan *GovReportData, 1024)
	datas        GovReportDatas
	chanEnd      = make(chan bool)
	reportMu     sync.Mutex
	reportCancel context.CancelFunc
	reportInited atomic.Bool
)

func PostReportData(data *GovReportData) {
	if data == nil || !reportInited.Load() {
		return
	}
	select {
	case chanSig <- data:
	default:
		go func() {
			chanSig <- data
		}()
	}
}

func SendReport() {
	if !reportInited.Load() {
		return
	}
	chanEnd <- true
	<-chanEnd
}

func reportData() error {
	//上报数据
	heads := make(map[string]any)
	heads["Content-Type"] = "application/json;charset=utf-8"
	heads["appId"] = SmAppId
	heads["bizId"] = SmBizId
	heads["timestamps"] = strconv.FormatInt(time.Now().UnixNano()/1e6, 10)

	bytes, err := json.Marshal(datas)
	if err != nil {
		E("gov report marshal err=%v", err)
		return err
	}

	cipherBytes, err := AESGCMEncrypt(SmAppSecret, string(bytes))
	if err != nil {
		E("gov report encrypt err=%v", err)
		return err
	}
	body := fmt.Sprintf(`{"data":"%s"}`, base64.StdEncoding.EncodeToString(cipherBytes))
	plainText := fmt.Sprintf("%sappId%sbizId%stimestamps%s%s", SmAppSecret, SmAppId, SmBizId, heads["timestamps"], body)
	signByte := sha256.Sum256([]byte(plainText))
	heads["sign"] = hex.EncodeToString(signByte[:])

	ret, err := HttpPost(SmlUrl, body, heads)
	if err != nil {
		E("gov report http err=%v", err)
		return err
	}
	I("gov report result=%s", ret)
	return nil
}

func flushReportBatch() {
	if len(datas.Collections) == 0 {
		return
	}
	if err := reportData(); err == nil {
		datas.Collections = make([]*GovReportData, 0)
	} else if len(datas.Collections) > maxPendingGovReports {
		trim := len(datas.Collections) - maxPendingGovReports
		datas.Collections = append([]*GovReportData(nil), datas.Collections[trim:]...)
		for i := range datas.Collections {
			datas.Collections[i].No = i + 1
		}
	}
}

func InitReport(appId, bizId, appSecret, url string) {
	reportMu.Lock()
	defer reportMu.Unlock()

	if reportCancel != nil {
		reportCancel()
		reportCancel = nil
	}

	SmAppId = appId
	SmBizId = bizId
	SmAppSecret = appSecret
	SmlUrl = url

	datas.Collections = make([]*GovReportData, 0)
	ctx, cancel := context.WithCancel(context.Background())
	reportCancel = cancel
	reportInited.Store(true)
	ticker := time.NewTicker(time.Minute * 5)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				flushReportBatch()
			case data := <-chanSig:
				data.No = len(datas.Collections) + 1
				datas.Collections = append(datas.Collections, data)

				if data.Debug || data.No > 50 {
					flushReportBatch()
				}
			case <-chanEnd:
				flushReportBatch()
				chanEnd <- true
			}
		}
	}()
}
