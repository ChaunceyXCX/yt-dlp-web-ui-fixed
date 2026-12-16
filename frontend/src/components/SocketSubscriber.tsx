import * as O from 'fp-ts/Option'
import { useEffect, useMemo, useRef } from 'react'
import { useNavigate } from 'react-router-dom'
import { take, timer } from 'rxjs'
import { downloadsState } from '../atoms/downloads'
import { rpcPollingTimeState } from '../atoms/rpc'
import { serverAddressAndPortState } from '../atoms/settings'
import { connectedState } from '../atoms/status'
import { useSubscription } from '../hooks/observable'
import { useToast } from '../hooks/toast'
import { useI18n } from '../hooks/useI18n'
import { useRPC } from '../hooks/useRPC'
import { REFRESH_TASKS_EVENT } from '../console/data'
import { ProcessStatus } from '../types'
import { datetimeCompareFunc, isRPCResponse } from '../utils'
import { useAtom, useAtomValue, useSetAtom } from 'jotai'

interface Props extends React.HTMLAttributes<HTMLBaseElement> { }

const SocketSubscriber: React.FC<Props> = () => {
  const [connected, setIsConnected] = useAtom(connectedState)
  const setDownloads = useSetAtom(downloadsState)

  const serverAddressAndPort = useAtomValue(serverAddressAndPortState)
  const rpcPollingTime = useAtomValue(rpcPollingTimeState)

  const { i18n } = useI18n()
  const { client } = useRPC()
  const { pushMessage } = useToast()

  // the poll runs every second: skipping identical payloads keeps the whole
  // page from re-rendering while nothing changes
  const lastPayload = useRef<string>('')
  const idleTicks = useRef(0)

  const navigate = useNavigate()

  const socketOnce$ = useMemo(() => client.socket$.pipe(take(1)), [])

  useEffect(() => {
    if (!connected) {
      socketOnce$.subscribe(() => {
        setIsConnected(true)
        pushMessage(
          `${i18n.t('toastConnected')} (${serverAddressAndPort})`,
          "success"
        )
      })
    }
  }, [connected])

  useSubscription(
    client.socket$,
    event => {
      if (!isRPCResponse(event)) { return }
      if (!Array.isArray(event.result)) { return }

      if (event.result) {
        // tasks whose metadata fetch failed carry an empty info.url: they must
        // still be listed (with their url and error), otherwise a failed
        // download is completely invisible in the UI
        return setDownloads(
          O.of([...event.result].sort((a, b) => datetimeCompareFunc(
            b.info.created_at,
            a.info.created_at,
          ))),
        )
      }
      setDownloads(O.none)
    },
    err => {
      console.error(err)
      pushMessage(
        `${i18n.t('rpcConnErr')} (${serverAddressAndPort})`,
        "error"
      ),
        navigate(`/error`)
    }
  )

  // while every task is in a terminal state there is nothing to follow in real
  // time: poll at a fifth of the rate instead of hammering the server (and the
  // renderer) once per second
  const downloads = useAtomValue(downloadsState)
  const active = O.isSome(downloads)
    && downloads.value.some((d) => d.progress.process_status <= ProcessStatus.DOWNLOADING)

  const interval = active ? rpcPollingTime : Math.max(rpcPollingTime * 5, 5000)

  useEffect(() => {
    if (connected) {
      const sub = timer(0, interval).subscribe(() => client.running())
      return () => sub.unsubscribe()
    }
  }, [connected, client, interval])

  // any component can ask for an immediate refresh (task created, retried...):
  // the polling interval alone makes a fresh task appear seconds late
  useEffect(() => {
    const handler = () => {
      if (connected) client.running()
    }
    window.addEventListener(REFRESH_TASKS_EVENT, handler)
    return () => window.removeEventListener(REFRESH_TASKS_EVENT, handler)
  }, [connected, client])

  return null
}

export default SocketSubscriber