package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"go-ai-baseline/internal/access"
	"go-ai-baseline/internal/iot"
	"go-ai-baseline/internal/thingmodel"
)

// Demo data follows the same product, device and observation paths as the API.
func seedDemo(ctx context.Context, pool, ts *pgxpool.Pool) error {
	models, err := thingmodel.LoadEmbedded()
	if err != nil {
		return err
	}
	adapters, err := access.NewRegistry(access.NewSimA(), access.NewSimB())
	if err != nil {
		return err
	}
	svc := iot.NewService(iot.NewPostgresStore(pool), iot.NewTimeseriesPG(ts), models)
	svc.SetAdapters(adapters)
	defer svc.Close()
	for _, tenant := range []int64{1, 2} {
		actor := iot.Principal{TenantID: tenant, Username: "demo-seed", Permissions: []string{iot.PermRead, iot.PermWrite, iot.PermServiceCall}}
		if err := seedTenant(iot.WithPrincipal(ctx, actor), svc); err != nil {
			return fmt.Errorf("seed demo tenant %d: %w", tenant, err)
		}
	}
	if err := svc.FlushHistory(ctx); err != nil {
		return err
	}
	slog.Info("demo initialized", "tenants", 2)
	return nil
}

type demoTarget struct {
	code, name, template, adapter, parent string
}

func seedTenant(ctx context.Context, svc *iot.Service) error {
	products, err := svc.ListProducts(ctx)
	if err != nil {
		return err
	}
	devices, err := svc.ListDevices(ctx)
	if err != nil {
		return err
	}
	byCode := make(map[string]iot.Product)
	bySN := make(map[string]iot.Device)
	for _, p := range products {
		byCode[p.Code] = p
	}
	for _, d := range devices {
		bySN[d.SN] = d
	}
	targets := []demoTarget{
		{"card-a", "双路发送卡 A", "sending_card", access.SimACode, ""},
		{"card-b", "双路发送卡 B", "sending_card", access.SimBCode, ""},
		{"sensor-a", "环境探头 A", "env_sensor", access.SimACode, "card-a"},
		{"sensor-b", "环境探头 B", "env_sensor", access.SimBCode, "card-b"},
		{"manual-card", "手工采集卡", "sending_card", access.ManualCode, ""},
	}
	for _, target := range targets {
		p, found := byCode[target.code]
		if !found {
			input := iot.CreateProductInput{Code: target.code, Name: target.name, TemplateID: target.template, AdapterCode: target.adapter}
			if target.template == "sending_card" {
				input.Params = map[string]any{"outputCount": 2, "maxResolutionWidth": 1920}
			}
			p, err = svc.CreateProduct(ctx, input)
			if err != nil {
				return err
			}
		}
		if p.Creator != "demo-seed" || p.AdapterCode != target.adapter {
			return fmt.Errorf("demo product conflict: %s", target.code)
		}
		sn := "DEMO-" + target.code
		dev, found := bySN[sn]
		if !found {
			input := iot.CreateDeviceInput{SN: sn, ProductID: p.ID, Name: target.name}
			if target.parent != "" {
				parent := bySN["DEMO-"+target.parent]
				input.ParentID = &parent.ID
			}
			dev, err = svc.CreateDevice(ctx, input)
			if err != nil {
				return err
			}
			bySN[sn] = dev
		}
		if dev.Creator != "demo-seed" || dev.ProductID != p.ID {
			return fmt.Errorf("demo device conflict: %s", sn)
		}
		_, latest, err := svc.GetDevice(ctx, dev.ID)
		if err != nil {
			return err
		}
		if len(latest) > 0 || dev.LifecycleState != iot.LifecycleEnabled {
			continue
		}
		if target.adapter == access.ManualCode {
			_, err = svc.ReportTelemetry(ctx, dev.ID, []iot.TelemetryInput{{ModuleInstance: "output:2", Identifier: "brightness", Value: 40}})
		} else {
			var observation iot.Observation
			observation, err = svc.Simulate(ctx, dev.ID, string(access.ScenarioNormal))
			if err == nil && observation.Updated == 0 {
				return fmt.Errorf("no demo observation for %s", target.code)
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}
