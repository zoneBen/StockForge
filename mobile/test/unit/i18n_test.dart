import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/i18n/i18n.dart';

void main() {
  group('AppStrings', () {
    test('returns Chinese by default', () {
      const strings = AppStrings(AppLanguage.zh);
      expect(strings('nav.dashboard'), '工作台');
      expect(strings.navSettings, '设置');
    });

    test('returns English labels', () {
      const strings = AppStrings(AppLanguage.en);
      expect(strings('nav.dashboard'), 'Workbench');
      expect(strings('dashboard.sales'), 'Sales');
    });

    test('falls back to the key for unknown messages', () {
      const strings = AppStrings(AppLanguage.en);
      expect(strings('unknown.key'), 'unknown.key');
    });
  });

  test('AppLanguage.fromCode handles variants', () {
    expect(AppLanguage.fromCode('en'), AppLanguage.en);
    expect(AppLanguage.fromCode('en-US'), AppLanguage.en);
    expect(AppLanguage.fromCode('zh-CN'), AppLanguage.zh);
    expect(AppLanguage.fromCode(null), AppLanguage.zh);
  });
}
