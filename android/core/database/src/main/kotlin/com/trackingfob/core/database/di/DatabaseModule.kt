package com.trackingfob.core.database.di

import android.content.Context
import androidx.room3.Room
import androidx.sqlite.driver.AndroidSQLiteDriver
import com.trackingfob.core.database.TrackingfobDatabase
import com.trackingfob.core.database.dao.EntryDao
import com.trackingfob.core.database.dao.EntryListKeyDao
import com.trackingfob.core.database.dao.FolderDao
import com.trackingfob.core.database.dao.MenuCacheDao
import com.trackingfob.core.database.dao.PendingStateDao
import com.trackingfob.core.database.dao.SubscriptionDao
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import kotlinx.coroutines.Dispatchers
import javax.inject.Singleton

@Module
@InstallIn(SingletonComponent::class)
object DatabaseModule {

    @Provides
    @Singleton
    fun provideDatabase(@ApplicationContext context: Context): TrackingfobDatabase =
        Room.databaseBuilder<TrackingfobDatabase>(context, "trackingfob.db")
            .setDriver(AndroidSQLiteDriver())
            .setQueryCoroutineContext(Dispatchers.IO)
            // Everything in the database is a cache of the server (plus the state queue), so
            // a schema change may simply rebuild it before the first migration is written.
            .fallbackToDestructiveMigration(dropAllTables = true)
            .build()

    @Provides fun folderDao(db: TrackingfobDatabase): FolderDao = db.folderDao()
    @Provides fun subscriptionDao(db: TrackingfobDatabase): SubscriptionDao = db.subscriptionDao()
    @Provides fun entryDao(db: TrackingfobDatabase): EntryDao = db.entryDao()
    @Provides fun pendingStateDao(db: TrackingfobDatabase): PendingStateDao = db.pendingStateDao()
    @Provides fun menuCacheDao(db: TrackingfobDatabase): MenuCacheDao = db.menuCacheDao()
    @Provides fun entryListKeyDao(db: TrackingfobDatabase): EntryListKeyDao = db.entryListKeyDao()
}
