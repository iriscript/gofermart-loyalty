package httpclient

import "github.com/iriscript/gofermart-loyalty/internal/configs"
import "github.com/go-resty/resty/v2"

var scoringSystemClient *resty.Client

func InitScoringSystemClient(cfg *configs.Configuration) error {
	scoringSystemClient = resty.New()
	scoringSystemClient.SetDebug(cfg.ScoringSystem.DebugMode)
	return nil
}

func GetScoringSystemClient() *resty.Client {
	return scoringSystemClient
}

func CloseScoringSystemClient() error {
	if scoringSystemClient != nil {
		return nil
	}

	scoringSystemClient.GetClient().CloseIdleConnections()
	return nil
}
