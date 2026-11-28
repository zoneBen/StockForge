import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../core/config/app_config.dart';
import '../core/i18n/i18n.dart';
import 'router.dart';
import 'theme.dart';

class StockForgeApp extends ConsumerWidget {
  const StockForgeApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final router = ref.watch(routerProvider);
    final language = ref.watch(languageProvider);
    return MaterialApp.router(
      title: AppConfig.appName,
      debugShowCheckedModeBanner: false,
      theme: stockForgeLightTheme(),
      darkTheme: stockForgeDarkTheme(),
      themeMode: ThemeMode.system,
      locale: switch (language) {
        AppLanguage.zh => const Locale('zh', 'CN'),
        AppLanguage.en => const Locale('en', 'US'),
      },
      supportedLocales: const <Locale>[Locale('zh', 'CN'), Locale('en', 'US')],
      localizationsDelegates: GlobalMaterialLocalizations.delegates,
      routerConfig: router,
    );
  }
}
