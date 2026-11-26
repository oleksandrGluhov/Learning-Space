import { useEffect, useState } from 'react'

/**
 * Як useState, але значення дублюється в localStorage.
 * Сховище може бути недоступне (приватний режим, заблоковані дані сайту) —
 * тоді все працює, просто нічого не запам'ятовується.
 */
export default function usePersistedState(key, initial) {
  const [value, setValue] = useState(() => {
    try {
      const raw = localStorage.getItem(key)
      if (raw !== null) return JSON.parse(raw)
    } catch {
      // пошкоджений JSON або недоступне сховище — беремо початкове значення
    }
    return initial
  })

  useEffect(() => {
    try {
      localStorage.setItem(key, JSON.stringify(value))
    } catch {
      // сховище недоступне — ігноруємо
    }
  }, [key, value])

  return [value, setValue]
}
