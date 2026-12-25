import { describe, expect, it } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import AlgorithmPlayground from './AlgorithmPlayground'

describe('algorithm playground', () => {
  it('accepts within capacity and rejects excess for every algorithm', () => {
    for (const algorithm of [
      'fixed',
      'sliding-log',
      'sliding-counter',
      'token-bucket',
      'leaky-bucket',
    ]) {
      const view = render(
        <AlgorithmPlayground algorithm={algorithm} capacity={1} rate={1} windowSec={10} />,
      )
      const send = screen.getByText('Send request')
      fireEvent.click(send)
      fireEvent.click(send)
      expect(screen.getByText('Rate limited')).toBeTruthy()
      view.unmount()
    }
  })
})
