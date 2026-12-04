package app

import (
	"fmt"
	"strings"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

func (c *SettingsController) SetModelCatalogSource(source ports.SettingsModelCatalogSource) {
	c.mu.Lock()
	c.modelCatalogSource = source
	c.catalogGeneration++
	c.snapshot.CatalogLoading = false
	c.mu.Unlock()
}
func (c *SettingsController) SetShellCatalogSource(source ports.SettingsShellCatalogSource) {
	c.mu.Lock()
	c.shellCatalogSource = source
	c.catalogGeneration++
	c.snapshot.CatalogLoading = false
	c.mu.Unlock()
}
func (c *SettingsController) LoadCatalog() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	c.catalogGeneration++
	generation := c.catalogGeneration
	modelSource, shellSource := c.modelCatalogSource, c.shellCatalogSource
	c.snapshot.CatalogLoading = true
	c.snapshot.CatalogError = ""
	c.workers.Add(1)
	c.mu.Unlock()
	c.fireSettingsNotify()
	go func() {
		defer c.workers.Done()
		var model contracts.GitModelCatalog
		var shells []contracts.SettingsTerminalShell
		var modelErr, shellErr error
		if modelSource == nil {
			modelErr = fmt.Errorf("模型目录不可用")
		} else {
			model, modelErr = modelSource.GetModelCatalog(c.ctx)
		}
		if c.ctx.Err() != nil {
			return
		}
		if shellSource == nil {
			shellErr = fmt.Errorf("终端目录不可用")
		} else {
			shells, shellErr = shellSource.GetShellOptions(c.ctx)
		}
		c.mu.Lock()
		if c.closed || c.catalogGeneration != generation {
			c.mu.Unlock()
			return
		}
		c.snapshot.CatalogLoading = false
		var issues []string
		if modelErr != nil {
			issues = append(issues, modelErr.Error())
		} else {
			// configuredSelection 属于 AppSettings owner；目录投影不另存一份相同持久事实。
			model.ConfiguredSelection = nil
			c.snapshot.ModelCatalog = cloneSettingsCatalog(model)
		}
		if shellErr != nil {
			issues = append(issues, shellErr.Error())
		} else {
			c.snapshot.ShellOptions = append([]contracts.SettingsTerminalShell{}, shells...)
		}
		c.snapshot.CatalogError = strings.Join(issues, "; ")
		c.mu.Unlock()
		c.fireSettingsNotify()
	}()
	return true
}
func cloneSettingsCatalog(catalog contracts.GitModelCatalog) contracts.GitModelCatalog {
	catalog.Models = append([]contracts.GitModelOption{}, catalog.Models...)
	if catalog.PreferredSelection != nil {
		v := *catalog.PreferredSelection
		catalog.PreferredSelection = &v
	}
	if catalog.ConfiguredSelection != nil {
		v := *catalog.ConfiguredSelection
		catalog.ConfiguredSelection = &v
	}
	return catalog
}
