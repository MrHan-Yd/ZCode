import { useState } from "react";
import { LoaderCircle } from "lucide-react";
import {
  BROWSER_USE_DEFAULT_BROWSER_NAMES,
  BROWSER_USE_EXTENSIONS_PAGE_URLS,
  DEFAULT_BROWSER_USE_DEFAULT_BROWSER,
  browserUseDefaultBrowserSchema,
} from "@zcode/shared";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select.js";
import { toast } from "@/components/ui/toast.js";
import { useSettings } from "@/hooks/useSettingService.js";
import { useZCodeIntl } from "@/i18n/IntlProvider.js";
import { logger } from "@/logger.js";
import { SettingsRow } from "@/settings/SettingsPageParts.js";

/**
 * 「默认浏览器」选择：持久化到本机设置。本 fork 尚未接入 Chrome/Edge 扩展桥，
 * 选中外部浏览器时明确展示能力状态，不改变现有内置 WebContents 浏览器行为。
 */
export function DefaultBrowserSettings() {
  const { intl } = useZCodeIntl();
  const { settings, update } = useSettings();
  const [saving, setSaving] = useState(false);
  const label = intl.formatMessage({ id: "settings.browser.otherBrowser.defaultBrowser" });
  const value = settings?.browserUseDefaultBrowser ?? DEFAULT_BROWSER_USE_DEFAULT_BROWSER;

  const handleValueChange = async (rawValue: string) => {
    const parsed = browserUseDefaultBrowserSchema.safeParse(rawValue);
    if (!parsed.success || parsed.data === value) return;
    setSaving(true);
    try {
      await update({ browserUseDefaultBrowser: parsed.data });
    } catch (error) {
      logger.warn("[settings] 更新默认浏览器失败", { error: String(error) });
      toast(intl.formatMessage({ id: "settings.browser.otherBrowser.saveError" }));
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <SettingsRow
        label={label}
        description={intl.formatMessage({
          id: "settings.browser.otherBrowser.defaultBrowserDescription",
        })}
        control={
          <Select
            value={value}
            disabled={saving || !settings}
            onValueChange={(next) => void handleValueChange(next)}
          >
            <SelectTrigger
              size="lg"
              className="w-full min-w-0 justify-between"
              aria-label={label}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent position="popper" align="end" sideOffset={4}>
              {browserUseDefaultBrowserSchema.options.map((browser) => (
                <SelectItem key={browser} value={browser}>
                  {intl.formatMessage({ id: `settings.browser.otherBrowser.option.${browser}` })}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        }
      />
      {value !== "iab" ? (
        <SettingsRow
          label={intl.formatMessage({
            id: `settings.browser.otherBrowser.control.${value}`,
          })}
          control={
            <span
              role="status"
              data-state="unavailable"
              className="inline-flex items-center gap-1 rounded-md bg-surface px-2 py-0.5 text-ui-sm text-foreground-subtle"
            >
              {saving ? <LoaderCircle className="size-3.5 animate-spin" aria-hidden="true" /> : null}
              {intl.formatMessage({ id: "settings.browser.otherBrowser.unavailable" })}
            </span>
          }
          detail={
            <div className="space-y-1 text-ui-base text-foreground-subtle">
              <div>{intl.formatMessage({ id: "settings.browser.otherBrowser.capabilityUnavailable" })}</div>
              <div>
                {intl.formatMessage(
                  { id: "settings.browser.otherBrowser.extensionHint" },
                  {
                    browser: BROWSER_USE_DEFAULT_BROWSER_NAMES[value],
                    url: BROWSER_USE_EXTENSIONS_PAGE_URLS[value],
                  },
                )}
              </div>
            </div>
          }
        />
      ) : null}
    </>
  );
}
