package domain

import (
	"fmt"
	"log"
)

// AlertStrategy defines the behavior for different types of alerts
type AlertStrategy interface {
	SendAlert(signal *Signal) error
}

type P0AlertStrategy struct{}

func (s *P0AlertStrategy) SendAlert(signal *Signal) error {
	// Simulate immediate paging (e.g., PagerDuty)
	log.Printf("[P0 ALERT] PAGING ON-CALL: Component %s is failing! Msg: %s\n", signal.ComponentID, signal.Message)
	return nil
}

type P1AlertStrategy struct{}

func (s *P1AlertStrategy) SendAlert(signal *Signal) error {
	// Simulate SMS/Slack notification
	log.Printf("[P1 ALERT] Sending Slack/SMS: Component %s issue. Msg: %s\n", signal.ComponentID, signal.Message)
	return nil
}

type P2AlertStrategy struct{}

func (s *P2AlertStrategy) SendAlert(signal *Signal) error {
	// Simulate Email notification
	log.Printf("[P2 ALERT] Sending Email: Component %s warning. Msg: %s\n", signal.ComponentID, signal.Message)
	return nil
}

// AlertContext uses a strategy to send an alert
type AlertContext struct {
	strategy AlertStrategy
}

func NewAlertContext(strategy AlertStrategy) *AlertContext {
	return &AlertContext{strategy: strategy}
}

func (c *AlertContext) SetStrategy(strategy AlertStrategy) {
	c.strategy = strategy
}

func (c *AlertContext) Execute(signal *Signal) error {
	if c.strategy == nil {
		return fmt.Errorf("no alert strategy set")
	}
	return c.strategy.SendAlert(signal)
}

func GetAlertStrategyBySeverity(severity string) AlertStrategy {
	switch severity {
	case "P0":
		return &P0AlertStrategy{}
	case "P1":
		return &P1AlertStrategy{}
	case "P2":
		return &P2AlertStrategy{}
	default:
		return &P2AlertStrategy{} // Default to lowest
	}
}
