package com.saascore.frontend

import android.annotation.SuppressLint
import android.content.Context
import android.os.Handler
import android.os.Looper
import android.view.View
import android.webkit.JavascriptInterface
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import io.flutter.plugin.common.StandardMessageCodec
import io.flutter.plugin.platform.PlatformView
import io.flutter.plugin.platform.PlatformViewFactory

class TrialMapViewFactory(private val messenger: BinaryMessenger) :
    PlatformViewFactory(StandardMessageCodec.INSTANCE) {
    override fun create(context: Context, viewId: Int, args: Any?): PlatformView =
        TrialMapView(context, messenger, viewId)
}

/** The trial server's Google map page, with JSON messages to and from Dart. */
@SuppressLint("SetJavaScriptEnabled")
private class TrialMapView(context: Context, messenger: BinaryMessenger, id: Int) :
    PlatformView, MethodChannel.MethodCallHandler {
    private val main = Handler(Looper.getMainLooper())
    private val channel = MethodChannel(messenger, "waddify/trial_map_$id")
    private val web = WebView(context)
    private var disposed = false

    init {
        web.settings.javaScriptEnabled = true
        web.addJavascriptInterface(Bridge(), "WaddifyBridge")
        web.webViewClient = object : WebViewClient() {
            // The map page is the only page: links in it open nothing.
            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest) = true

            override fun onReceivedError(
                view: WebView,
                request: WebResourceRequest,
                error: WebResourceError,
            ) {
                if (request.isForMainFrame) {
                    emit("{\"type\":\"error\",\"message\":\"map page not reachable\"}")
                }
            }
        }
        channel.setMethodCallHandler(this)
    }

    override fun getView(): View = web

    override fun onMethodCall(call: MethodCall, result: MethodChannel.Result) {
        when (call.method) {
            "load" -> web.loadUrl(call.arguments as String)
            // The argument is JSON written by the app, so it is a JS literal.
            "send" -> web.evaluateJavascript("trialMap.receive(${call.arguments as String})", null)
            else -> return result.notImplemented()
        }
        result.success(null)
    }

    override fun dispose() {
        disposed = true
        channel.setMethodCallHandler(null)
        web.removeJavascriptInterface("WaddifyBridge")
        web.destroy()
    }

    private fun emit(json: String) {
        main.post { if (!disposed) channel.invokeMethod("event", json) }
    }

    private inner class Bridge {
        @JavascriptInterface
        fun post(json: String) = emit(json)
    }
}
