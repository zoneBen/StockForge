import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../config/app_config.dart';

/// Supported UI languages. Business data stays language-neutral; only labels
/// and messages are translated.
enum AppLanguage {
  zh('zh-CN', '简体中文'),
  en('en-US', 'English');

  const AppLanguage(this.code, this.label);

  final String code;
  final String label;

  static AppLanguage fromCode(String? code) {
    return switch (code) {
      'en-US' || 'en' => AppLanguage.en,
      _ => AppLanguage.zh,
    };
  }
}

/// Flat message catalog. Keys are shared with the desktop client where the
/// wording is identical; missing English entries fall back to Chinese.
class AppStrings {
  const AppStrings(this.language);

  final AppLanguage language;

  static const Map<String, String> _zh = <String, String>{
    'nav.dashboard': '工作台',
    'nav.documents': '单据',
    'nav.retail': '零售',
    'nav.inventory': '库存',
    'nav.finance': '财务',
    'nav.production': '生产',
    'nav.masterData': '主数据',
    'nav.settings': '设置',
    'nav.todos': '待办中心',
    'settings.connection': '连接',
    'settings.server': '服务器地址',
    'settings.editServer': '修改服务器地址',
    'settings.clientVersion': '客户端版本',
    'settings.account': '账号与权限',
    'settings.capabilities': '能力集',
    'settings.serverVersion': '服务端版本',
    'settings.security': '安全',
    'settings.refreshToken': '刷新令牌',
    'settings.accessToken': '访问令牌',
    'settings.transport': '传输安全',
    'settings.logout': '退出登录',
    'settings.language': '语言',
    'settings.languageHint': '切换后立即生效',
    'dashboard.snapshot': '经营快照',
    'dashboard.todos': '待办',
    'dashboard.all': '全部',
    'dashboard.sales': '销售额',
    'dashboard.receivable': '应收未收',
    'dashboard.stockAlert': '库存预警',
    'dashboard.workOrders': '在制工作单',
    'dashboard.cash': '资金余额',
    'common.retry': '重试',
    'common.refresh': '刷新',
  };

  static const Map<String, String> _en = <String, String>{
    'nav.dashboard': 'Workbench',
    'nav.documents': 'Documents',
    'nav.retail': 'Retail',
    'nav.inventory': 'Inventory',
    'nav.finance': 'Finance',
    'nav.production': 'Production',
    'nav.masterData': 'Master data',
    'nav.settings': 'Settings',
    'nav.todos': 'Todo center',
    'settings.connection': 'Connection',
    'settings.server': 'Server address',
    'settings.editServer': 'Edit server address',
    'settings.clientVersion': 'Client version',
    'settings.account': 'Account & permissions',
    'settings.capabilities': 'Capabilities',
    'settings.serverVersion': 'Server version',
    'settings.security': 'Security',
    'settings.refreshToken': 'Refresh token',
    'settings.accessToken': 'Access token',
    'settings.transport': 'Transport security',
    'settings.logout': 'Sign out',
    'settings.language': 'Language',
    'settings.languageHint': 'Applies immediately',
    'dashboard.snapshot': 'Business snapshot',
    'dashboard.todos': 'Todos',
    'dashboard.all': 'All',
    'dashboard.sales': 'Sales',
    'dashboard.receivable': 'Receivables',
    'dashboard.stockAlert': 'Low stock',
    'dashboard.workOrders': 'Open work orders',
    'dashboard.cash': 'Cash balance',
    'common.retry': 'Retry',
    'common.refresh': 'Refresh',
  };

  String call(String key) {
    return (language == AppLanguage.en ? _en[key] : _zh[key]) ??
        _zh[key] ??
        key;
  }

  String get navDashboard => call('nav.dashboard');
  String get navDocuments => call('nav.documents');
  String get navRetail => call('nav.retail');
  String get navInventory => call('nav.inventory');
  String get navFinance => call('nav.finance');
  String get navProduction => call('nav.production');
  String get navMasterData => call('nav.masterData');
  String get navSettings => call('nav.settings');
}

class LanguageController extends Notifier<AppLanguage> {
  static const String key = 'sf.language';

  @override
  AppLanguage build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    return AppLanguage.fromCode(prefs.getString(key));
  }

  Future<void> set(AppLanguage language) async {
    final prefs = ref.read(sharedPreferencesProvider);
    await prefs.setString(key, language.code);
    state = language;
  }
}

final languageProvider = NotifierProvider<LanguageController, AppLanguage>(
  LanguageController.new,
);

final stringsProvider = Provider<AppStrings>((ref) {
  return AppStrings(ref.watch(languageProvider));
});
