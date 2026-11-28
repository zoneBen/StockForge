import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../data/models/retail.dart';
import '../../data/repositories/retail_repository.dart';

typedef RetailDailyCloseArgs = ({String date, String warehouseId});

/// Daily close report for one business date, optionally narrowed to a
/// warehouse. The server applies the caller's warehouse data scope.
final retailDailyCloseProvider = FutureProvider.autoDispose
    .family<RetailDailyClose, RetailDailyCloseArgs>((ref, args) {
      final warehouseId = args.warehouseId.trim();
      return ref
          .watch(retailRepositoryProvider)
          .getDailyClose(
            date: args.date,
            warehouseId: warehouseId.isEmpty ? null : warehouseId,
          );
    });
