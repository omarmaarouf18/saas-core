package com.saascore.frontend

import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine

class MainActivity : FlutterActivity() {
    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        // Trial builds only: created only when TRIAL_MAP_URL is set in Dart.
        flutterEngine.platformViewsController.registry.registerViewFactory(
            "waddify/trial_map",
            TrialMapViewFactory(flutterEngine.dartExecutor.binaryMessenger),
        )
    }
}
