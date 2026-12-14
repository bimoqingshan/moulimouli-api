export type GeetestProof = {
  lot_number: string
  captcha_output: string
  pass_token: string
  gen_time: string
}

type GeetestInstance = {
  onReady: (handler: () => void) => void
  onSuccess: (handler: () => void) => void
  onError: (handler: () => void) => void
  onFail: (handler: () => void) => void
  onClose: (handler: () => void) => void
  showCaptcha: () => void
  getValidate: () => GeetestProof | false
  destroy: () => void
}

type InitGeetest = (
  options: Record<string, unknown>,
  callback: (instance: GeetestInstance) => void
) => void

declare global {
  interface Window {
    initGeetest4?: InitGeetest
  }
}

let loading: Promise<InitGeetest> | undefined

function loadGeetest(): Promise<InitGeetest> {
  if (window.initGeetest4) return Promise.resolve(window.initGeetest4)
  if (loading) return loading
  loading = new Promise<InitGeetest>((resolve, reject) => {
    const script = document.createElement('script')
    const fail = () => {
      clearTimeout(timer)
      script.remove()
      reject(new Error('GeeTest SDK unavailable'))
    }
    const timer = window.setTimeout(fail, 10000)
    script.src = 'https://static.geetest.com/v4/gt4.js'
    script.async = true
    script.addEventListener('error', fail, { once: true })
    script.addEventListener(
      'load',
      () => {
        clearTimeout(timer)
        if (window.initGeetest4) resolve(window.initGeetest4)
        else fail()
      },
      { once: true }
    )
    document.head.appendChild(script)
  }).finally(() => {
    loading = undefined
  })
  return loading
}

const languages: Record<string, string> = {
  zh: 'zho',
  zhCN: 'zho',
  zhTW: 'zho-tw',
  'zh-TW': 'zho-tw',
  en: 'eng',
  ja: 'jpn',
  fr: 'fra',
  ru: 'rus',
  vi: 'vie',
}

export async function requestGeetest(
  captchaId: string,
  language: string,
  signal: AbortSignal
): Promise<GeetestProof | null> {
  const init = await loadGeetest()
  if (signal.aborted) return null
  return new Promise((resolve, reject) => {
    let instance: GeetestInstance | undefined
    let settled = false
    const finish = (proof?: GeetestProof | null) => {
      if (settled) return
      settled = true
      clearTimeout(timer)
      signal.removeEventListener('abort', cancel)
      if (proof === undefined) reject(new Error('GeeTest verification failed'))
      else resolve(proof)
      instance?.destroy()
    }
    const cancel = () => finish(null)
    const fail = () => finish()
    let timer = window.setTimeout(fail, 10000)
    signal.addEventListener('abort', cancel)
    try {
      init(
        {
          captchaId,
          product: 'bind',
          language: languages[language] ?? 'eng',
          protocol: 'https://',
          timeout: 10000,
          onError: fail,
        },
        (captcha) => {
          if (settled) {
            captcha.destroy()
            return
          }
          instance = captcha
          captcha.onClose(cancel)
          captcha.onError(fail)
          captcha.onFail(fail)
          captcha.onSuccess(() => {
            if (settled) return
            const proof = captcha.getValidate()
            if (!proof) return fail()
            const { lot_number, captcha_output, pass_token, gen_time } = proof
            if (
              ![lot_number, captcha_output, pass_token, gen_time].every(
                (v) => typeof v === 'string' && v.length > 0
              )
            ) {
              return fail()
            }
            finish({ lot_number, captcha_output, pass_token, gen_time })
          })
          captcha.onReady(() => {
            if (settled) return
            clearTimeout(timer)
            timer = window.setTimeout(fail, 120000)
            try {
              captcha.showCaptcha()
            } catch {
              fail()
            }
          })
        }
      )
    } catch {
      fail()
    }
  })
}
