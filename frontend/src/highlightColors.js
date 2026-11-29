// Кольори виділень. id збігаються з тим, що приймає бекенд (red, orange, green, blue, pink).
// fill/border — кружечок на панелі, mark — заливка виділення на сторінці.
export const HIGHLIGHT_COLORS = [
  { id: 'red', fill: '#ffc7c2', border: '#f24822', mark: 'rgba(242, 72, 34, 0.35)' },
  { id: 'orange', fill: '#ffe0c2', border: '#ffa629', mark: 'rgba(255, 166, 41, 0.4)' },
  { id: 'green', fill: '#cdf4d3', border: '#66d575', mark: 'rgba(102, 213, 117, 0.4)' },
  { id: 'blue', fill: '#c2e5ff', border: '#0d99ff', mark: 'rgba(13, 153, 255, 0.3)' },
  { id: 'pink', fill: '#ffc2ec', border: '#f849c1', mark: 'rgba(248, 73, 193, 0.3)' },
]

export const markColor = (id) => HIGHLIGHT_COLORS.find((c) => c.id === id)?.mark ?? HIGHLIGHT_COLORS[0].mark
