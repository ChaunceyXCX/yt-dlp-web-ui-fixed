/**
 * Types and client helpers for the subscription (cron scheduled downloads)
 * feature.
 *
 * This module was referenced by the subscriptions UI but never committed, which
 * left three views unable to type check (`Cannot find module
 * '../services/subscriptions'`).
 */

import { ffetch } from '../lib/httpClient'
import type { PaginatedResponse } from '../types'

/** A scheduled download, mirroring the JSON returned by /subscriptions. */
export type Subscription = {
  id: string
  url: string
  /** extra yt-dlp parameters, forwarded to the downloader */
  params: string
  /** cron expression describing when the subscription runs */
  cron_expression: string
}

/** Payload accepted when creating a subscription (the id is server assigned). */
export type NewSubscription = Omit<Subscription, 'id'>

export const listSubscriptions = (baseURL: string, startId = 0, limit = 10) =>
  ffetch<PaginatedResponse<Subscription[]>>(
    `${baseURL}/subscriptions?id=${startId}&limit=${limit}`
  )()

export const submitSubscription = (baseURL: string, sub: NewSubscription) =>
  ffetch<void>(`${baseURL}/subscriptions`, {
    method: 'POST',
    body: JSON.stringify(sub),
  })()

export const updateSubscription = (baseURL: string, sub: Subscription) =>
  ffetch<void>(`${baseURL}/subscriptions`, {
    method: 'PATCH',
    body: JSON.stringify(sub),
  })()

export const removeSubscription = (baseURL: string, id: string) =>
  ffetch<void>(`${baseURL}/subscriptions/${id}`, {
    method: 'DELETE',
  })()