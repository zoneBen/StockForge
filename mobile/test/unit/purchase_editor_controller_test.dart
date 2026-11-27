import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/network/api_error.dart';
import 'package:stockforge_mobile/data/repositories/documents_repository.dart';
import 'package:stockforge_mobile/features/purchasing/purchase_receipt_editor_controller.dart';

import '../support/fixtures.dart';

void main() {
  final provider = purchaseEditorControllerProvider('100');

  Future<void> waitForLoad(ProviderContainer container) async {
    for (var attempt = 0; attempt < 50; attempt++) {
      if (!container.read(provider).loading) return;
      await Future<void>.delayed(Duration.zero);
    }
    fail('editor controller did not finish loading');
  }

  test('reconciles the optimistic version after a PUT response of 0', () async {
    final repository = FakeDocumentsRepository(
      detail: fixtureDetail(version: 2),
      updateDetail: fixtureDetail(version: 0),
    );
    final container = ProviderContainer(
      overrides: [documentsRepositoryProvider.overrideWithValue(repository)],
    );
    addTearDown(container.dispose);
    final subscription = container.listen(provider, (_, _) {});
    addTearDown(subscription.close);

    await waitForLoad(container);
    expect(container.read(provider).version, 2);

    final first = await container.read(provider.notifier).saveDraft();
    expect(first.ok, isTrue);
    expect(container.read(provider).version, 3);
    expect(repository.updateVersions, <int?>[2]);

    final second = await container.read(provider.notifier).saveDraft();
    expect(second.ok, isTrue);
    expect(container.read(provider).version, 4);
    expect(repository.updateVersions, <int?>[2, 3]);
  });

  test('maps 409 to a conflict outcome and preserves local version', () async {
    final repository = FakeDocumentsRepository(
      detail: fixtureDetail(version: 2),
      updateFailure: const ApiException(
        message: '版本冲突',
        code: 'VERSION_CONFLICT',
        statusCode: 409,
        traceId: 'trace-409',
      ),
    );
    final container = ProviderContainer(
      overrides: [documentsRepositoryProvider.overrideWithValue(repository)],
    );
    addTearDown(container.dispose);
    final subscription = container.listen(provider, (_, _) {});
    addTearDown(subscription.close);

    await waitForLoad(container);
    final outcome = await container.read(provider.notifier).saveDraft();

    expect(outcome.ok, isFalse);
    expect(outcome.conflict, isTrue);
    expect(outcome.traceId, 'trace-409');
    expect(container.read(provider).version, 2);
    expect(container.read(provider).dirty, isFalse);
  });
}
