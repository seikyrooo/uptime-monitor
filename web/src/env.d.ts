import 'vue-router'

declare module 'vue-router' {
  interface RouteMeta {
    /** Shown without signing in. */
    open?: boolean
    /** Shown to anyone, signed in or not, without the app's header. */
    public?: boolean
  }
}
