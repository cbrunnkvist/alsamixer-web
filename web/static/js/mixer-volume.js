;(function () {
  window.app = window.app || {}
  var active = null
  var states = new WeakMap()

  function render(input) {
    var volume = input.value
    input.setAttribute('aria-valuetext', volume + '%')
    var wrapper = input.closest('.mixer-control__volume')
    wrapper.style.setProperty('--volume-percent', volume + '%')
    var output = wrapper.querySelector('.mixer-control__value')
    if (output) output.textContent = volume
  }

  // Serialize requests per slider so the last value cannot be overwritten by
  // an older request that happens to finish later.
  function send(input, final) {
    var state = states.get(input) || { pending: null, busy: false, timer: null, last: 0, confirmed: input.defaultValue }
    states.set(input, state)
    if (state.pending === input.value || (state.pending === null && state.lastValue === input.value)) return
    state.pending = input.value
    if (state.busy) return
    if (state.timer) { clearTimeout(state.timer); state.timer = null }
    var delay = final ? 0 : Math.max(0, 100 - (Date.now() - state.last))
    if (delay) { state.timer = setTimeout(function () { state.timer = null; sendPending(input, state) }, delay); return }
    sendPending(input, state)
  }

  function sendPending(input, state) {
    if (state.busy || state.pending === null) return
    var value = state.pending
    state.pending = null
    state.lastValue = value
    state.busy = true
    state.last = Date.now()
    var url = '/card/' + input.dataset.cardId + '/volume/' + input.dataset.volumeId
    var status = input.closest('.mixer-control__body').querySelector('[data-volume-status]')
    fetch(url, { method: 'POST', body: new URLSearchParams({ value: value }) })
      .then(function (response) {
        if (!response.ok) throw new Error('Volume change rejected')
        return response.json()
      })
      .then(function (result) {
        state.confirmed = String(result.value)
        status.textContent = ''
        status.hidden = true
        if (state.pending === null && active !== input) {
          input.value = state.confirmed
          render(input)
        }
      })
      .catch(function () {
        state.lastValue = null
        status.hidden = false
        status.textContent = 'Volume change rejected by the mixer.'
        if (state.pending === null) {
          input.value = state.confirmed
          render(input)
        }
      })
      .finally(function () {
        state.busy = false
        if (state.pending !== null) sendPending(input, state)
      })
  }

  window.app.confirmMixerVolume = function (input, value) {
    input.defaultValue = String(value)
    var state = states.get(input)
    if (state) {
      state.confirmed = String(value)
      if (state.busy || state.pending !== null) return
      state.lastValue = null
    }
    if (active === input) return
    input.value = String(value)
    render(input)
  }

  document.addEventListener('pointerdown', function (event) {
    var input = event.target.closest('.mixer-control__range')
    if (!input) return
    active = input
    if (window.app.setActiveDrag) window.app.setActiveDrag(input.dataset.cardId, input.dataset.volumeId)
  })
  document.addEventListener('input', function (event) {
    var input = event.target.closest('.mixer-control__range')
    if (!input) return
    render(input)
    send(input, false)
  })
  document.addEventListener('change', function (event) {
    var input = event.target.closest('.mixer-control__range')
    if (!input) return
    render(input)
    send(input, true)
  })

  document.addEventListener('click', function (event) {
    var control = event.target.closest('.mixer-control:not(.is-filtered)')
    if (!control) return

    var field = event.target.closest('.mixer-control__range, .mixer-control__toggle')
    if (!field) field = control.querySelector('.mixer-control__range:not(:disabled), .mixer-control__toggle:not(:disabled)')
    if (field && event.isTrusted) field.focus({ preventScroll: true })
  })

  document.addEventListener('keydown', function (event) {
    if (event.defaultPrevented || event.isComposing || event.repeat ||
        event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return

    var target = event.target
    if (!target.matches('.mixer-control__range, .mixer-control__toggle')) return
    var control = target.closest('.mixer-control:not(.is-filtered)')
    if (!control) return

    if (event.key === 'm') {
      var mute = control.querySelector('.mixer-control__toggle--mute:not(:disabled)')
      if (!mute) return
      event.preventDefault()
      mute.click()
      return
    }

    if (!/^[0-9]$/.test(event.key)) return
    var input = control.querySelector('.mixer-control__range:not(:disabled)')
    if (!input) return

    event.preventDefault()
    var fraction = (Number(event.key) || 10) / 10
    var min = Number(input.min)
    var max = Number(input.max)
    var value = String(Math.round(min + (max - min) * fraction))
    if (input.value === value) return

    input.value = value
    input.dispatchEvent(new Event('change', { bubbles: true }))
  })

  function endDrag() {
    if (!active) return
    var input = active
    active = null
    send(input, true)
    var state = states.get(input)
    if (state && !state.busy && state.pending === null) {
      input.value = state.confirmed
      render(input)
    }
    if (window.app.clearActiveDrag) window.app.clearActiveDrag()
  }
  document.addEventListener('pointerup', endDrag)
  document.addEventListener('pointercancel', endDrag)
})()
