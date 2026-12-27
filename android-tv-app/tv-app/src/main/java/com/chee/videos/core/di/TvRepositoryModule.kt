package com.chee.videos.core.di

import com.chee.videos.core.repository.ConnectionServerRepository
import com.chee.videos.core.repository.ServerRepository
import com.chee.videos.feature.tv.NetworkTvRepository
import com.chee.videos.feature.tv.TvRepository
import com.chee.videos.feature.tv.TvUpdateRepository
import com.chee.videos.feature.tv.TvUpdateSource
import dagger.Binds
import dagger.Module
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import javax.inject.Singleton

@Module
@InstallIn(SingletonComponent::class)
abstract class TvRepositoryModule {
    @Binds
    internal abstract fun bindTvUpdateSource(impl: TvUpdateRepository): TvUpdateSource

    @Binds
    @Singleton
    abstract fun bindTvDramaStore(impl: com.chee.videos.feature.tv.TvDramaRepository): com.chee.videos.feature.tv.TvDramaStore

    @Binds
    @Singleton
    abstract fun bindTvRepository(impl: NetworkTvRepository): TvRepository

    @Binds
    @Singleton
    abstract fun bindConnectionServerRepository(impl: ServerRepository): ConnectionServerRepository
}
