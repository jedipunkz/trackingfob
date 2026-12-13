package com.trackingfob.core.data.di

import javax.inject.Qualifier

/** Coroutine scope that lives as long as the process (fire-and-forget background work). */
@Qualifier
@Retention(AnnotationRetention.BINARY)
annotation class ApplicationScope
