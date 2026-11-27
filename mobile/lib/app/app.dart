import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../core/config/app_config.dart';
import 'router.dart';
import 'theme.dart';

class StockForgeApp extends ConsumerWidget {
  const StockForgeApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final router = ref.watch(routerProvider);
    return MaterialApp.router(
      title: AppConfig.appName,
      debugShowCheckedModeBanner: false,
      theme: stockForgeLightTheme(),
      darkTheme: stockForgeDarkTheme(),
      themeMode: ThemeMode.system,
      routerConfig: router,
    );
  }
}
