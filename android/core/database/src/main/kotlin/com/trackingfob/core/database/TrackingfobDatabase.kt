package com.trackingfob.core.database

import androidx.room3.Database
import androidx.room3.RoomDatabase
import com.trackingfob.core.database.dao.EntryDao
import com.trackingfob.core.database.dao.EntryListKeyDao
import com.trackingfob.core.database.dao.FolderDao
import com.trackingfob.core.database.dao.MenuCacheDao
import com.trackingfob.core.database.dao.PendingStateDao
import com.trackingfob.core.database.dao.SubscriptionDao
import com.trackingfob.core.database.entity.EntryEntity
import com.trackingfob.core.database.entity.EntryListKeyEntity
import com.trackingfob.core.database.entity.FolderEntity
import com.trackingfob.core.database.entity.MenuCacheEntity
import com.trackingfob.core.database.entity.PendingStateEntity
import com.trackingfob.core.database.entity.SubscriptionEntity

@Database(
    version = 1,
    entities = [
        FolderEntity::class,
        SubscriptionEntity::class,
        EntryEntity::class,
        PendingStateEntity::class,
        MenuCacheEntity::class,
        EntryListKeyEntity::class,
    ],
    exportSchema = true,
)
abstract class TrackingfobDatabase : RoomDatabase() {
    abstract fun folderDao(): FolderDao
    abstract fun subscriptionDao(): SubscriptionDao
    abstract fun entryDao(): EntryDao
    abstract fun pendingStateDao(): PendingStateDao
    abstract fun menuCacheDao(): MenuCacheDao
    abstract fun entryListKeyDao(): EntryListKeyDao
}
