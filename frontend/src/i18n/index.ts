import { createI18n } from 'vue-i18n'
import zhCN from '../locales/zh-CN.json'
import enUS from '../locales/en-US.json'

export type SupportedLocale = 'zh-CN' | 'en-US'

export const i18n = createI18n({
  legacy: false,
  locale: 'zh-CN',
  fallbackLocale: 'zh-CN',
  messages: {
    'zh-CN': zhCN,
    'en-US': enUS,
  },
})

export function setAppLocale(locale: string) {
  const normalized: SupportedLocale = locale === 'en-US' ? 'en-US' : 'zh-CN'
  i18n.global.locale.value = normalized
  document.documentElement.lang = normalized
}
