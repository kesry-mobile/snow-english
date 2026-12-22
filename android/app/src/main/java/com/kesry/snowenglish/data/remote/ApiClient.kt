package com.kesry.snowenglish.data.remote

import com.kesry.snowenglish.util.AppJson
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory

/** Retrofit 客户端工厂：baseUrl 仅为占位，真实地址由 BaseUrlInterceptor 注入。 */
object ApiClient {
    fun create(client: OkHttpClient): ApiService {
        val retrofit = Retrofit.Builder()
            .baseUrl("http://localhost/")
            .client(client)
            .addConverterFactory(AppJson.instance.asConverterFactory("application/json".toMediaType()))
            .build()
        return retrofit.create(ApiService::class.java)
    }
}
