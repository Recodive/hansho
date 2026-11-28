<script setup lang="ts">
useHead({ title: 'Home' })
const session = useSession()
const cards = [
  {
    to: '/pair',
    title: 'Pair a person',
    text: 'Make a pair code. The person scans it with the Hansho app to start receiving messages.'
  },
  {
    to: '/people',
    title: 'People',
    text: 'See who is paired and on which devices. Remove someone who should stop receiving messages.'
  },
  {
    to: '/channels',
    title: 'Channels',
    text: 'Make and change channels: how loud their messages may get, and who may receive them.'
  },
  {
    to: '/groups',
    title: 'Groups',
    text: 'Name a list of people, such as your on-call team, to let a channel include or leave out all of them at once.'
  },
  {
    to: '/templates',
    title: 'Templates',
    text: 'Change how a message looks in the app. Start from an example, or ask an AI to write one.'
  },
  {
    to: '/sounds',
    title: 'Sounds',
    text: 'Upload the sounds that play when a notification arrives.'
  },
  {
    to: '/feeds',
    title: 'Feeds',
    text: "See the live data your software has published for the app's widgets, and change who sees it."
  },
  {
    to: '/send',
    title: 'Send a test message',
    text: 'Send a message to one person to check that a channel reaches them.'
  },
  {
    to: '/keys',
    title: 'API keys',
    text: 'Keys let your own software send messages through this hub. Make a new one or switch one off.'
  },
  {
    to: '/settings',
    title: 'Settings',
    text: 'See the name, address and logo this hub is using, and how to change them.'
  }
]
</script>

<template>
  <h1>{{ session?.hub }}</h1>
  <p class="lead">This is where you look after who receives messages from {{ session?.hub }}. Choose what you want to do.</p>
  <ul class="cards">
    <li v-for="c in cards" :key="c.to"><NuxtLink class="card" :to="c.to"><strong>{{ c.title }}</strong><span>{{ c.text }}</span></NuxtLink></li>
  </ul>
</template>
