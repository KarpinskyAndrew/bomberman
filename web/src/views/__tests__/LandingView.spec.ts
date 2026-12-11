import { afterEach, describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import LandingView from '../LandingView.vue'
import router from '@/router'
import i18n from '@/i18n'

function mountLanding() {
  return mount(LandingView, { global: { plugins: [router] } })
}

describe('LandingView', () => {
  it('shows the game title', () => {
    const wrapper = mountLanding()
    expect(wrapper.get('h1').text()).toBe('BomberMan Online')
  })

  it('has no map size picker: the shared arena uses the server map', () => {
    const wrapper = mountLanding()

    expect(wrapper.find('[role="radiogroup"]').exists()).toBe(false)
  })

  it('Play links to the local arena', () => {
    const wrapper = mountLanding()

    const play = wrapper.get('a')
    expect(play.text()).toBe('Play')
    expect(play.attributes('href')).toBe('/arena/local')
  })

  describe('in Hungarian', () => {
    afterEach(() => {
      i18n.global.locale.value = 'en'
    })

    it('shows the Hungarian texts', () => {
      i18n.global.locale.value = 'hu'
      const wrapper = mountLanding()

      expect(wrapper.get('p').text()).toBe('Valós idejű arénacsaták elszabadult űrlényekkel.')
      expect(wrapper.get('a').text()).toBe('Játék')
    })
  })
})
